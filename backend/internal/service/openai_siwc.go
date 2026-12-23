package service

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/google/uuid"
)

const OpenAISIWCEnabledKey = "openai_siwc"

// OpenAISIWCProxyKey 存储账号为 SIWC 授权单独指定的代理 ID；
// 未设置时 SIWC 授权/刷新沿用账号自身代理。
const OpenAISIWCProxyKey = "siwc_proxy_id"

type OpenAISIWCRepository interface {
	SIWCRegistration(context.Context, int64, string) (string, string, error)
	GetSIWCCredentials(context.Context, int64) (string, error)
	SaveSIWCCredentials(context.Context, int64, map[string]any, string, string, bool) (bool, error)
}

type openAISIWCTokenClient interface {
	SIWCToken(context.Context, url.Values, string, string) (*openai.TokenResponse, *openai.SIWCIdentity, error)
}

type siwcGrant struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	ClientID     string `json:"client_id"`
	HostID       string `json:"host_id"`
	Subject      string `json:"subject"`
	Email        string `json:"email"`
	Workspace    string `json:"workspace"`
	Scope        string `json:"scope"`
	ExpiresAt    int64  `json:"expires_at"`
}

type OpenAISIWCTask struct {
	ID           int64      `json:"id,omitempty"`
	AccountID    int64      `json:"account_id,omitempty"`
	OAuthProfile string     `json:"oauth_profile,omitempty"`
	Status       string     `json:"status"`
	Stage        string     `json:"stage"`
	Error        string     `json:"error,omitempty"`
	Attempt      int        `json:"attempt,omitempty"`
	CreatedAt    time.Time  `json:"created_at,omitempty"`
	UpdatedAt    time.Time  `json:"updated_at,omitempty"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
}

type OpenAISIWCStatus struct {
	Bound     bool            `json:"bound"`
	Enabled   bool            `json:"enabled"`
	Task      *OpenAISIWCTask `json:"task,omitempty"`
	ExpiresAt int64           `json:"expires_at,omitempty"`
}

type OpenAISIWCService struct {
	accountRepo AccountRepository
	proxyRepo   ProxyRepository
	oauth       *OpenAIOAuthService
	repo        OpenAISIWCRepository
	encryptor   SecretEncryptor
}

func NewOpenAISIWCService(accountRepo AccountRepository, proxyRepo ProxyRepository, oauth *OpenAIOAuthService, repo OpenAISIWCRepository, encryptor SecretEncryptor) *OpenAISIWCService {
	return &OpenAISIWCService{accountRepo: accountRepo, proxyRepo: proxyRepo, oauth: oauth, repo: repo, encryptor: encryptor}
}

func isSIWCEligibleAccount(a *Account) bool {
	return a != nil && a.Platform == PlatformOpenAI && a.Type == AccountTypeOAuth && !a.IsShadow() && !a.IsOpenAIPersonalAccessToken() && !a.IsOpenAIAgentIdentity()
}

func (a *Account) IsSIWCEnabled() bool {
	return isSIWCEligibleAccount(a) && a.Extra[OpenAISIWCEnabledKey] == true
}

// SIWCProxyID 返回账号为 SIWC 授权单独配置的代理 ID；未设置或非法时返回 nil。
func (a *Account) SIWCProxyID() *int64 {
	if a == nil || a.Extra == nil {
		return nil
	}
	raw, exists := a.Extra[OpenAISIWCProxyKey]
	if !exists || raw == nil {
		return nil
	}
	if id := int64(parseExtraInt(raw)); id > 0 {
		return &id
	}
	return nil
}

func (s *OpenAISIWCService) accountFor(ctx context.Context, id int64) (*Account, error) {
	if s == nil || s.accountRepo == nil {
		return nil, infraerrors.ServiceUnavailable("OPENAI_SIWC_UNAVAILABLE", "SIWC account storage is unavailable")
	}
	account, err := s.accountRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if account == nil || account.Platform != PlatformOpenAI || account.Type != AccountTypeOAuth || account.IsShadow() || account.IsOpenAIPersonalAccessToken() || account.IsOpenAIAgentIdentity() {
		return nil, infraerrors.BadRequest("OPENAI_SIWC_ACCOUNT_INVALID", "SIWC requires an OpenAI OAuth parent account")
	}
	return account, nil
}

func (s *OpenAISIWCService) reauthProxyURL(ctx context.Context, proxyID *int64) (string, error) {
	if proxyID == nil {
		return "", nil
	}
	if s.proxyRepo == nil {
		return "", infraerrors.ServiceUnavailable("OPENAI_SIWC_PROXY_UNAVAILABLE", "SIWC proxy storage is unavailable")
	}
	proxy, err := s.proxyRepo.GetByID(ctx, *proxyID)
	if err != nil {
		return "", err
	}
	if proxy == nil {
		return "", nil
	}
	return proxy.URL(), nil
}

// authorizationProxyURL 解析 SIWC 授权流量（浏览器重登、回调换 token、令牌刷新）
// 的出站代理：账号级 siwc_proxy_id 覆盖优先，否则沿用账号代理。
func (s *OpenAISIWCService) authorizationProxyURL(ctx context.Context, account *Account) (string, error) {
	proxyID := account.ProxyID
	if override := account.SIWCProxyID(); override != nil {
		proxyID = override
	}
	return s.reauthProxyURL(ctx, proxyID)
}

func (s *OpenAISIWCService) readSIWCGrant(ctx context.Context, id int64) (string, *siwcGrant, error) {
	if s == nil || s.repo == nil || s.encryptor == nil {
		return "", nil, infraerrors.ServiceUnavailable("OPENAI_SIWC_UNAVAILABLE", "SIWC credential storage is unavailable")
	}
	ciphertext, err := s.repo.GetSIWCCredentials(ctx, id)
	if err != nil {
		return "", nil, errors.New("failed to read SIWC credentials")
	}
	if ciphertext == "" {
		return "", nil, nil
	}
	plain, err := s.encryptor.Decrypt(ciphertext)
	if err != nil {
		return "", nil, errors.New("failed to decrypt SIWC credentials")
	}
	var grant siwcGrant
	if json.Unmarshal([]byte(plain), &grant) != nil || grant.ClientID == "" || grant.Subject == "" {
		return "", nil, errors.New("invalid saved SIWC credentials")
	}
	return ciphertext, &grant, nil
}

func (s *OpenAISIWCService) SIWCStatus(ctx context.Context, id int64) (*OpenAISIWCStatus, error) {
	account, err := s.accountFor(ctx, id)
	if err != nil {
		return nil, err
	}
	_, grant, err := s.readSIWCGrant(ctx, id)
	if err != nil {
		return nil, err
	}
	status := &OpenAISIWCStatus{Enabled: account.IsSIWCEnabled()}
	if grant != nil {
		status.Bound = grant.AccessToken != "" && grant.RefreshToken != "" && openai.HasSIWCPermission(grant.Scope)
		status.ExpiresAt = grant.ExpiresAt
	}
	return status, nil
}

func (s *OpenAISIWCService) BeginSIWCAuthorization(ctx context.Context, id int64) (*OpenAIAuthURLResult, error) {
	account, err := s.accountFor(ctx, id)
	if err != nil {
		return nil, err
	}
	proxy, err := s.authorizationProxyURL(ctx, account)
	if err != nil {
		return nil, err
	}
	return s.beginSIWCAuthorization(ctx, account, proxy)
}

func (s *OpenAISIWCService) beginSIWCAuthorization(ctx context.Context, account *Account, proxy string) (*OpenAIAuthURLResult, error) {
	if s.oauth == nil {
		return nil, infraerrors.ServiceUnavailable("OPENAI_SIWC_UNAVAILABLE", "SIWC OAuth service is unavailable")
	}
	host, previous, err := s.repo.SIWCRegistration(ctx, account.ID, "urn:uuid:"+uuid.NewString())
	if err != nil {
		return nil, errors.New("failed to prepare SIWC host registration")
	}
	clientID, hint := "", ""
	if previous != "" {
		plain, decryptErr := s.encryptor.Decrypt(previous)
		if decryptErr != nil {
			return nil, errors.New("failed to decrypt SIWC registration")
		}
		var grant siwcGrant
		if json.Unmarshal([]byte(plain), &grant) != nil {
			return nil, errors.New("invalid SIWC registration")
		}
		clientID, hint = grant.ClientID, grant.IDToken
	}
	state, err := openai.GenerateState()
	if err != nil {
		return nil, err
	}
	verifier, err := openai.GenerateCodeVerifier()
	if err != nil {
		return nil, err
	}
	nonce, err := openai.GenerateState()
	if err != nil {
		return nil, err
	}
	sessionID, err := openai.GenerateSessionID()
	if err != nil {
		return nil, err
	}
	s.oauth.sessionStore.Set(sessionID, &openai.OAuthSession{State: state, CodeVerifier: verifier, ClientID: clientID, ProxyURL: proxy,
		RedirectURI: openai.SIWCRedirectURI, CreatedAt: time.Now(), SIWCAccountID: account.ID, SIWCNonce: nonce, SIWCHostID: host,
		SIWCPreviousGrant: previous, SIWCExpectedCredentials: account.Credentials})
	return &OpenAIAuthURLResult{SessionID: sessionID, AuthURL: openai.BuildSIWCAuthorizationURL(state, openai.GenerateCodeChallenge(verifier), nonce, host, clientID, hint, account.GetCredential("email"))}, nil
}

func (s *OpenAISIWCService) CompleteSIWCAuthorization(ctx context.Context, id int64, sessionID, callback string) error {
	if s.oauth == nil {
		return infraerrors.ServiceUnavailable("OPENAI_SIWC_UNAVAILABLE", "SIWC OAuth service is unavailable")
	}
	session, ok := s.oauth.sessionStore.Get(sessionID)
	if !ok || session.SIWCAccountID != id {
		return infraerrors.BadRequest("OPENAI_SIWC_SESSION_INVALID", "SIWC session expired or belongs to another account")
	}
	if len(callback) > 4096 {
		return infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "Invalid SIWC callback")
	}
	u, err := url.Parse(callback)
	if err != nil || u.Scheme != "http" || u.Host != "127.0.0.1:1455" || u.Path != "/auth/callback" || u.RawPath != "" || u.User != nil || u.Fragment != "" {
		return infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "Invalid SIWC callback")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "Invalid SIWC callback")
	}
	for _, key := range []string{"state", "code", "client_id", "error"} {
		if len(q[key]) > 1 {
			return infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "Duplicate OAuth callback parameter")
		}
	}
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(session.State)) != 1 {
		return infraerrors.BadRequest("OPENAI_SIWC_STATE_INVALID", "Invalid SIWC state")
	}
	if q.Get("error") != "" {
		s.oauth.sessionStore.Delete(sessionID)
		return infraerrors.BadRequest("OPENAI_SIWC_CONSENT_REQUIRED", "SIWC authorization was declined or requires user interaction")
	}
	clientID := q.Get("client_id")
	if session.ClientID != "" {
		if clientID != "" && clientID != session.ClientID {
			return infraerrors.BadRequest("OPENAI_SIWC_CLIENT_MISMATCH", "SIWC client changed")
		}
		clientID = session.ClientID
	}
	if clientID == "" || clientID == openai.SIWCDynamicClientID || q.Get("code") == "" {
		return infraerrors.BadRequest("OPENAI_SIWC_REGISTRATION_INCOMPLETE", "SIWC callback requires code and issued client ID")
	}
	consumed, valid := s.oauth.sessionStore.Take(sessionID)
	if !valid || consumed != session {
		return infraerrors.Conflict("OPENAI_SIWC_SESSION_CONSUMED", "SIWC session was already used")
	}
	client, ok := s.oauth.oauthClient.(openAISIWCTokenClient)
	if !ok {
		return errors.New("SIWC token client is unavailable")
	}
	exchangeCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	token, identity, err := client.SIWCToken(exchangeCtx, url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {q.Get("code")}, "code_verifier": {session.CodeVerifier}, "redirect_uri": {session.RedirectURI}}, session.ProxyURL, session.SIWCNonce)
	if err != nil {
		return err
	}
	if identity == nil || token.RefreshToken == "" {
		return errors.New("SIWC credentials are incomplete")
	}
	account, err := s.accountFor(ctx, id)
	if err != nil {
		return err
	}
	if err = validateSIWCIdentity(account, identity); err != nil {
		return err
	}
	if session.SIWCPreviousGrant != "" {
		plain, _ := s.encryptor.Decrypt(session.SIWCPreviousGrant)
		var previous siwcGrant
		if json.Unmarshal([]byte(plain), &previous) != nil || previous.Subject != identity.Subject {
			return errors.New("SIWC subscriber changed")
		}
	}
	grant := &siwcGrant{AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, IDToken: token.IDToken, ClientID: clientID, HostID: session.SIWCHostID, Subject: identity.Subject, Email: identity.Email, Workspace: account.GetCredential("chatgpt_account_id"), Scope: token.Scope, ExpiresAt: time.Now().Unix() + token.ExpiresIn}
	raw, err := json.Marshal(grant)
	if err != nil {
		return err
	}
	ciphertext, err := s.encryptor.Encrypt(string(raw))
	if err != nil {
		return errors.New("failed to encrypt SIWC credentials")
	}
	persistCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	changed, err := s.repo.SaveSIWCCredentials(persistCtx, id, session.SIWCExpectedCredentials, session.SIWCPreviousGrant, ciphertext, true)
	if err != nil {
		return err
	}
	if !changed {
		return infraerrors.Conflict("OPENAI_SIWC_ACCOUNT_CHANGED", "Account or SIWC registration changed during authorization; retry")
	}
	return nil
}

func validateSIWCIdentity(account *Account, identity *openai.SIWCIdentity) error {
	if account == nil || identity == nil || strings.TrimSpace(identity.Subject) == "" {
		return errors.New("SIWC verified subscriber identity is missing")
	}
	email := strings.TrimSpace(account.GetCredential("email"))
	if email == "" || !strings.EqualFold(email, strings.TrimSpace(identity.Email)) {
		return infraerrors.Conflict("OPENAI_SIWC_EMAIL_MISMATCH", "SIWC subscriber email does not match the account")
	}
	return nil
}

func (s *OpenAISIWCService) ValidateBulkSIWCUpdate(ctx context.Context, input *BulkUpdateAccountsInput, targetsByID map[int64]*Account) error {
	if input == nil {
		return nil
	}
	rawProxy, existsProxy := input.Extra[OpenAISIWCProxyKey]
	if existsProxy {
		if rawProxy != nil && parseExtraInt(rawProxy) <= 0 {
			return infraerrors.BadRequest("OPENAI_SIWC_PROXY_INVALID", "siwc_proxy_id must be a positive proxy ID")
		}
		for _, accountID := range input.AccountIDs {
			account, ok := targetsByID[accountID]
			if !ok || !isSIWCEligibleAccount(account) {
				return invalidBulkOpenAITarget(accountID, "siwc_proxy_id requires an OpenAI OAuth parent account")
			}
		}
	}
	raw, exists := input.Extra[OpenAISIWCEnabledKey]
	if !exists {
		return nil
	}
	enabled, ok := raw.(bool)
	if !ok {
		return infraerrors.BadRequest("OPENAI_SIWC_SETTING_INVALID", "openai_siwc must be a boolean")
	}
	for _, accountID := range input.AccountIDs {
		account, ok := targetsByID[accountID]
		if !ok || !isSIWCEligibleAccount(account) {
			return invalidBulkOpenAITarget(accountID, "SIWC requires an OpenAI OAuth parent account")
		}
		if !enabled {
			continue
		}
		_, grant, err := s.readSIWCGrant(ctx, accountID)
		if err != nil {
			return err
		}
		if grant == nil {
			return invalidBulkOpenAITarget(accountID, "SIWC authorization is required before enabling")
		}
		if err := validateSIWCGrant(account, grant); err != nil {
			return invalidBulkOpenAITarget(accountID, "valid SIWC authorization is required before enabling")
		}
	}
	return nil
}

// ValidateOpenAISIWCProxyExtra 校验 SIWC 授权代理覆盖值：仅 OpenAI OAuth 父账号可携带，
// 显式值必须为正整数代理 ID。
func ValidateOpenAISIWCProxyExtra(platform, accountType string, extra map[string]any) error {
	raw, exists := extra[OpenAISIWCProxyKey]
	if !exists {
		return nil
	}
	if platform != PlatformOpenAI || accountType != AccountTypeOAuth {
		return infraerrors.BadRequest("OPENAI_SIWC_PROXY_INVALID", "siwc_proxy_id is only supported on OpenAI OAuth accounts")
	}
	if raw == nil {
		return nil
	}
	if parseExtraInt(raw) > 0 {
		return nil
	}
	return infraerrors.BadRequest("OPENAI_SIWC_PROXY_INVALID", "siwc_proxy_id must be a positive proxy ID")
}

// normalizeOpenAISIWCProxyExtra 归一化 SIWC 授权代理覆盖值：类型变更失去 SIWC 资格时
// 静默剔除该键（避免历史值阻塞账号类型切换），显式非法值直接拒绝，合法值统一存为 int64。
func normalizeOpenAISIWCProxyExtra(platform, accountType string, extra map[string]any) (map[string]any, error) {
	if extra == nil {
		return extra, nil
	}
	raw, exists := extra[OpenAISIWCProxyKey]
	if !exists {
		return extra, nil
	}
	if platform != PlatformOpenAI || accountType != AccountTypeOAuth {
		delete(extra, OpenAISIWCProxyKey)
		return extra, nil
	}
	if raw == nil {
		delete(extra, OpenAISIWCProxyKey)
		return extra, nil
	}
	if err := ValidateOpenAISIWCProxyExtra(platform, accountType, extra); err != nil {
		return nil, err
	}
	extra[OpenAISIWCProxyKey] = int64(parseExtraInt(raw))
	return extra, nil
}

var siwcRefreshLocks sync.Map

func lockSIWCRefresh(ctx context.Context, id int64, cache OpenAITokenCache) (func(), error) {
	actual, _ := siwcRefreshLocks.LoadOrStore(id, newContextMutex())
	mu, ok := actual.(*contextMutex)
	if !ok {
		return nil, errors.New("SIWC refresh lock is unavailable")
	}
	if err := mu.Lock(ctx); err != nil {
		return nil, err
	}
	key := "openai:siwc:account:" + strconv.FormatInt(id, 10)
	if cache != nil {
		acquired, err := cache.AcquireRefreshLock(ctx, key, 60*time.Second)
		if err != nil || !acquired {
			mu.Unlock()
			return nil, errors.New("SIWC refresh is busy; retry later")
		}
		return func() {
			defer mu.Unlock()
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			_ = cache.ReleaseRefreshLock(cleanup, key)
		}, nil
	}
	return mu.Unlock, nil
}

func (s *OpenAISIWCService) SIWCAccessToken(ctx context.Context, account *Account, cache OpenAITokenCache) (string, error) {
	_, grant, err := s.readSIWCGrant(ctx, account.ID)
	if err != nil {
		return "", err
	}
	if grant == nil {
		return "", infraerrors.BadRequest("OPENAI_SIWC_AUTH_REQUIRED", "Authorize SIWC for this account first")
	}
	if err = validateSIWCGrant(account, grant); err != nil {
		return "", err
	}
	if grant.ExpiresAt > time.Now().Add(openAITokenRefreshSkew).Unix() {
		return grant.AccessToken, nil
	}
	unlock, err := lockSIWCRefresh(ctx, account.ID, cache)
	if err != nil {
		return "", err
	}
	defer unlock()
	refreshCtx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	previous, grant, err := s.readSIWCGrant(refreshCtx, account.ID)
	if err != nil || grant == nil {
		return "", errors.New("SIWC authorization is unavailable")
	}
	fresh, err := s.accountFor(refreshCtx, account.ID)
	if err != nil {
		return "", err
	}
	if err = validateSIWCGrant(fresh, grant); err != nil {
		return "", err
	}
	if grant.ExpiresAt > time.Now().Add(openAITokenRefreshSkew).Unix() {
		return grant.AccessToken, nil
	}
	client, ok := s.oauth.oauthClient.(openAISIWCTokenClient)
	if !ok {
		return "", errors.New("SIWC token client is unavailable")
	}
	proxy, err := s.authorizationProxyURL(refreshCtx, fresh)
	if err != nil {
		return "", err
	}
	token, identity, err := client.SIWCToken(refreshCtx, url.Values{"grant_type": {"refresh_token"}, "client_id": {grant.ClientID}, "refresh_token": {grant.RefreshToken}}, proxy, "")
	if err != nil {
		return "", err
	}
	if identity != nil {
		if identity.Subject != grant.Subject {
			return "", errors.New("SIWC refresh subscriber mismatch")
		}
		if err = validateSIWCIdentity(fresh, identity); err != nil {
			return "", err
		}
	}
	grant.AccessToken = token.AccessToken
	grant.ExpiresAt = time.Now().Unix() + token.ExpiresIn
	if token.RefreshToken != "" {
		grant.RefreshToken = token.RefreshToken
	}
	if token.IDToken != "" {
		grant.IDToken = token.IDToken
	}
	if token.Scope != "" {
		grant.Scope = token.Scope
	}
	raw, err := json.Marshal(grant)
	if err != nil {
		return "", err
	}
	replacement, err := s.encryptor.Encrypt(string(raw))
	if err != nil {
		return "", errors.New("failed to encrypt refreshed SIWC credentials")
	}
	persistCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	changed, err := s.repo.SaveSIWCCredentials(persistCtx, account.ID, fresh.Credentials, previous, replacement, false)
	if err != nil || !changed {
		return "", errors.New("SIWC credentials changed or could not be saved; retry later")
	}
	return grant.AccessToken, nil
}

func validateSIWCGrant(account *Account, grant *siwcGrant) error {
	if !openai.HasSIWCPermission(grant.Scope) || grant.AccessToken == "" || grant.RefreshToken == "" || grant.ClientID == "" {
		return errors.New("SIWC plan usage authorization is missing")
	}
	if account.GetCredential("chatgpt_account_id") != grant.Workspace {
		return errors.New("SIWC workspace no longer matches the account")
	}
	if email := strings.TrimSpace(account.GetCredential("email")); email == "" || !strings.EqualFold(email, strings.TrimSpace(grant.Email)) {
		return errors.New("SIWC email no longer matches the account")
	}
	return nil
}

func (s *OpenAISIWCService) rejectSIWCAccessToken(ctx context.Context, account *Account, token string, cache OpenAITokenCache) {
	markCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	unlock, err := lockSIWCRefresh(markCtx, account.ID, cache)
	if err != nil {
		return
	}
	defer unlock()
	previous, grant, err := s.readSIWCGrant(markCtx, account.ID)
	if err != nil || grant == nil || grant.AccessToken != token {
		return
	}
	fresh, err := s.accountFor(markCtx, account.ID)
	if err != nil {
		return
	}
	grant.ExpiresAt = 0
	raw, err := json.Marshal(grant)
	if err != nil {
		return
	}
	ciphertext, err := s.encryptor.Encrypt(string(raw))
	if err != nil {
		return
	}
	_, _ = s.repo.SaveSIWCCredentials(markCtx, account.ID, fresh.Credentials, previous, ciphertext, false)
}
