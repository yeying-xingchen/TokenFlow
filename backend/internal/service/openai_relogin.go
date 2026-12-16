package service

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

type OpenAIReloginService struct {
	settings       SettingRepository
	httpClient     *http.Client
	loginMu        sync.Mutex
	logins         map[string]*OpenAITwoFALoginJob
	accountRepo    AccountRepository
	credentialRepo OpenAIReloginCredentialRepository
	encryptor      SecretEncryptor
}

type OpenAIReloginStoredCredentials struct {
	AccountID            int64
	LoginEmail           string
	PasswordCiphertext   string
	TOTPSecretCiphertext string
}

type OpenAIReloginCredentialRepository interface {
	UpsertCredentialConfig(context.Context, *OpenAIReloginStoredCredentials) error
	GetCredentialConfig(context.Context, int64) (*OpenAIReloginStoredCredentials, error)
}

func NewOpenAIReloginService(settings SettingRepository) *OpenAIReloginService {
	return &OpenAIReloginService{settings: settings, httpClient: &http.Client{}}
}

func (s *OpenAIReloginService) SetCredentialStore(accountRepo AccountRepository, repo OpenAIReloginCredentialRepository, encryptor SecretEncryptor) {
	s.accountRepo = accountRepo
	s.credentialRepo = repo
	s.encryptor = encryptor
}

func (s *OpenAIReloginService) Stop() { s.clearTwoFALogins() }

type OpenAIReloginCredentials struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	MFASecret string `json:"mfa_secret"`
}

type OpenAIReloginCredentialConfig struct {
	Configured     bool   `json:"configured"`
	CredentialMode string `json:"credential_mode"`
	LoginEmail     string `json:"login_email"`
}

func (s *OpenAIReloginService) CredentialEncryptionConfigured() bool {
	return s != nil && s.encryptor != nil
}

func (s *OpenAIReloginService) SaveCredentialConfig(ctx context.Context, accountID int64, entry OpenAIReloginCredentials) (*OpenAIReloginCredentialConfig, error) {
	if err := ValidateOpenAITwoFALogin(entry); err != nil {
		return nil, err
	}
	if s == nil || s.accountRepo == nil || s.credentialRepo == nil || s.encryptor == nil {
		return nil, errors.New("凭据加密存储不可用")
	}
	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if !isSIWCEligibleAccount(account) {
		return nil, errors.New("仅 OpenAI OAuth 父账号支持保存重登凭据")
	}
	email := strings.ToLower(strings.TrimSpace(entry.Email))
	passwordCiphertext, err := s.encryptor.Encrypt(entry.Password)
	if err != nil {
		return nil, errors.New("密码加密失败")
	}
	totpCiphertext, err := s.encryptor.Encrypt(strings.TrimSpace(entry.MFASecret))
	if err != nil {
		return nil, errors.New("2FA 密钥加密失败")
	}
	config := &OpenAIReloginStoredCredentials{AccountID: accountID, LoginEmail: email, PasswordCiphertext: passwordCiphertext, TOTPSecretCiphertext: totpCiphertext}
	if err := s.credentialRepo.UpsertCredentialConfig(ctx, config); err != nil {
		return nil, errors.New("重登凭据保存失败")
	}
	return &OpenAIReloginCredentialConfig{Configured: true, CredentialMode: "password_totp", LoginEmail: email}, nil
}

func validateGuardHTTPURL(raw, field string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New(field + " 不能为空")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.New(field + " 需要是合法的 http/https 地址")
	}
	return nil
}

func (s *OpenAIReloginService) relogin(ctx context.Context, cfg OpenAIReloginConfig, entry OpenAIReloginCredentials) (map[string]any, error) {
	payload := map[string]any{"action": "start", "email": entry.Email, "auth_mode": "password_2fa", "password": entry.Password, "mfa_secret": entry.MFASecret}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, errors.New("重登请求构造失败")
	}
	reqCtx, cancel := context.WithTimeout(ctx, 25*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, cfg.ReloginEndpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	applyGuardRequestHeaders(req, cfg.ReloginEndpoint, cfg.ReloginHeaders)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, errors.New(guardHTTPErrorCode(reqCtx, err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("重登接口返回 HTTP %d", resp.StatusCode)
	}
	result, _, err := readGuardResult(reqCtx, resp.Body, 8<<20, 60*time.Second)
	if err != nil {
		return nil, errors.New(guardReadErrorCode(err))
	}
	if credential, ok := result["credential"].(map[string]any); ok {
		if guardText(credential["access_token"]) == "" || guardText(credential["refresh_token"]) == "" || guardText(credential["id_token"]) == "" {
			return nil, errors.New("重登返回的凭据不完整")
		}
		if claims, err := openai.ParseIDToken(guardText(credential["id_token"])); err == nil {
			if plan := strings.TrimSpace(claims.GetUserInfo().PlanType); plan != "" {
				credential["plan_type"] = plan
			}
		}
		return credential, nil
	}
	if errorValue, ok := result["error"].(map[string]any); ok {
		code := strings.ToLower(guardText(errorValue["code"]))
		if code == "" {
			code = "relogin_rejected"
		}
		return nil, errors.New(code)
	}
	return nil, errors.New("重登未返回凭据")
}

func applyGuardRequestHeaders(req *http.Request, endpoint string, extra map[string]string) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/x-ndjson, application/json")
	origin := guardOrigin(endpoint)
	if origin != "" {
		req.Header.Set("Origin", origin)
		req.Header.Set("Referer", origin+"/")
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/131.0")
	for name, value := range extra {
		if strings.Contains(value, "{{uuid}}") {
			value = strings.ReplaceAll(value, "{{uuid}}", guardRandomID())
		}
		req.Header.Set(name, value)
	}
}

func validateGuardHeaders(in map[string]string, field string) error {
	for name, value := range in {
		if !validGuardHeaderName(name) {
			return fmt.Errorf("%s 包含非法请求头名称: %s", field, name)
		}
		if strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("%s 的请求头 %s 不能包含换行", field, name)
		}
	}
	return nil
}

func validGuardHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("!#$%&'*+-.^_`|~", r):
		default:
			return false
		}
	}
	return true
}

func guardOrigin(raw string) string {
	if parsed, err := url.Parse(raw); err == nil && parsed.Scheme != "" && parsed.Host != "" {
		return parsed.Scheme + "://" + parsed.Host
	}
	return raw
}

func guardRandomID() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buffer[:4]) + "-" + hex.EncodeToString(buffer[4:6]) + "-" + hex.EncodeToString(buffer[6:8]) + "-" + hex.EncodeToString(buffer[8:10]) + "-" + hex.EncodeToString(buffer[10:])
}

type guardCountingReader struct {
	mu        sync.Mutex
	reader    io.Reader
	bytesRead int64
	firstByte *time.Time
}

func (r *guardCountingReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 {
		r.mu.Lock()
		r.bytesRead += int64(n)
		if r.firstByte == nil {
			now := time.Now()
			r.firstByte = &now
		}
		r.mu.Unlock()
	}
	return n, err
}

type guardDecodeResult struct {
	event map[string]any
	err   error
}

func readGuardResult(ctx context.Context, body io.ReadCloser, maxBytes int64, idleTimeout time.Duration) (map[string]any, OpenAIReloginDiagnostic, error) {
	counter := &guardCountingReader{reader: io.LimitReader(body, maxBytes+1)}
	decoder := json.NewDecoder(bufio.NewReader(counter))
	diagnostic := OpenAIReloginDiagnostic{}
	for {
		resultCh := make(chan guardDecodeResult, 1)
		go func() {
			var event map[string]any
			err := decoder.Decode(&event)
			resultCh <- guardDecodeResult{event: event, err: err}
		}()
		timer := time.NewTimer(idleTimeout)
		var decoded guardDecodeResult
		select {
		case decoded = <-resultCh:
			if !timer.Stop() {
				<-timer.C
			}
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			_ = body.Close()
			return nil, guardDiagnosticBytes(diagnostic, counter), ctx.Err()
		case <-timer.C:
			_ = body.Close()
			return nil, guardDiagnosticBytes(diagnostic, counter), errors.New("guard response idle timeout")
		}
		diagnostic = guardDiagnosticBytes(diagnostic, counter)
		if decoded.err != nil {
			if errors.Is(decoded.err, io.EOF) {
				return nil, diagnostic, errors.New("guard response missing result")
			}
			if counter.bytesRead > maxBytes {
				return nil, diagnostic, errors.New("guard response too large")
			}
			return nil, diagnostic, errors.New("guard response malformed")
		}
		if counter.bytesRead > maxBytes {
			return nil, diagnostic, errors.New("guard response too large")
		}
		if payload, ok := guardResultPayload(decoded.event); ok {
			now := time.Now()
			diagnostic.ResultAt = &now
			diagnostic.Code = "result"
			return payload, guardDiagnosticBytes(diagnostic, counter), nil
		}
	}
}

func guardResultPayload(event map[string]any) (map[string]any, bool) {
	if guardText(event["type"]) == "result" {
		payload, ok := event["payload"].(map[string]any)
		return payload, ok
	}
	if status, hasStatus := event["status"]; hasStatus {
		switch strings.ToLower(guardText(status)) {
		case "active", "ok", "success", "succeeded", "failed", "error", "auth_failed":
			return event, true
		}
	}
	if _, hasCredential := event["credential"]; hasCredential {
		return event, true
	}
	if _, hasError := event["error"]; hasError {
		return event, true
	}
	return nil, false
}

type OpenAIReloginDiagnostic struct {
	Code        string     `json:"code,omitempty"`
	HTTPStatus  int        `json:"http_status,omitempty"`
	BytesRead   int64      `json:"bytes_read,omitempty"`
	HeadersAt   *time.Time `json:"headers_at,omitempty"`
	FirstByteAt *time.Time `json:"first_byte_at,omitempty"`
	ResultAt    *time.Time `json:"result_at,omitempty"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
}

func guardDiagnosticBytes(d OpenAIReloginDiagnostic, reader *guardCountingReader) OpenAIReloginDiagnostic {
	reader.mu.Lock()
	bytesRead, firstByte := reader.bytesRead, reader.firstByte
	reader.mu.Unlock()
	d.BytesRead = bytesRead
	if d.FirstByteAt == nil {
		d.FirstByteAt = firstByte
	}
	return d
}

func guardHTTPErrorCode(ctx context.Context, err error) string {
	if errors.Is(ctx.Err(), context.Canceled) {
		return "request_canceled"
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return "request_timeout"
	}
	return "connection_error"
}

func guardReadErrorCode(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "request_canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "request_timeout"
	case strings.Contains(err.Error(), "idle timeout"):
		return "idle_timeout"
	case strings.Contains(err.Error(), "too large"):
		return "response_too_large"
	case strings.Contains(err.Error(), "malformed"):
		return "malformed_response"
	case strings.Contains(err.Error(), "missing result"):
		return "missing_result"
	default:
		return "response_read_error"
	}
}

func guardText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	default:
		return strings.TrimSpace(fmt.Sprint(typed))
	}
}
