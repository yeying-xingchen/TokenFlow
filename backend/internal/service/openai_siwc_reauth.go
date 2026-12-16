package service

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/reauthruntime"
)

type OpenAISIWCReauthTaskRecord struct {
	ID                      int64
	AccountID               int64
	Status                  string
	Stage                   string
	WorkerID                string
	AuthSessionID           string
	ExpectedCredentialsHash string
	Error                   string
	Attempt                 int
	CreatedAt               time.Time
	UpdatedAt               time.Time
	FinishedAt              *time.Time
	OAuthProfile            string
}

type OpenAISIWCReauthTaskRepository interface {
	CreateSIWCTask(context.Context, int64, string, string) (*OpenAISIWCReauthTaskRecord, error)
	GetLatestSIWCTask(context.Context, int64) (*OpenAISIWCReauthTaskRecord, error)
	GetSIWCTask(context.Context, int64) (*OpenAISIWCReauthTaskRecord, error)
	ClaimNextSIWCTask(context.Context, string, time.Duration) (*OpenAISIWCReauthTaskRecord, error)
	BeginSIWCCallback(context.Context, int64, string) (*OpenAISIWCReauthTaskRecord, bool, error)
	UpdateSIWCStage(context.Context, int64, string, string) error
	MarkSIWCSucceeded(context.Context, int64, string) error
	MarkSIWCFailed(context.Context, int64, string, string) error
}

type OpenAISIWCReauthClaim struct {
	ProxyRequired     bool   `json:"proxy_required"`
	OAuthProfile      string `json:"oauth_profile"`
	ExpectedWorkspace string `json:"expected_workspace,omitempty"`
	TaskID            int64  `json:"task_id"`
	AccountID         int64  `json:"account_id"`
	LoginEmail        string `json:"login_email"`
	CredentialMode    string `json:"credential_mode"`
	Engine            string `json:"engine"`
	Password          string `json:"password,omitempty"`
	TOTPSecret        string `json:"totp_secret,omitempty"`
	AuthURL           string `json:"auth_url,omitempty"`
	ProxyURL          string `json:"proxy_url,omitempty"`
}

type OpenAISIWCReauthService struct {
	siwc           *OpenAISIWCService
	tasks          OpenAISIWCReauthTaskRepository
	credentialRepo OpenAIReloginCredentialRepository
	worker         *reauthruntime.Manager
	workerToken    string
}

func NewOpenAISIWCReauthService(siwc *OpenAISIWCService, tasks OpenAISIWCReauthTaskRepository, credentialRepo OpenAIReloginCredentialRepository, worker *reauthruntime.Manager, workerToken string) *OpenAISIWCReauthService {
	return &OpenAISIWCReauthService{siwc: siwc, tasks: tasks, credentialRepo: credentialRepo, worker: worker, workerToken: workerToken}
}

func (s *OpenAISIWCReauthService) Stop() {
	if s != nil && s.worker != nil {
		s.worker.Stop()
	}
}

func (s *OpenAISIWCReauthService) WorkerAuthentication(token string) (bool, bool) {
	configured := strings.TrimSpace(s.workerToken) != ""
	return configured, configured && subtle.ConstantTimeCompare([]byte(token), []byte(s.workerToken)) == 1
}

func safeSIWCReauthTask(record *OpenAISIWCReauthTaskRecord) *OpenAISIWCTask {
	if record == nil {
		return nil
	}
	return &OpenAISIWCTask{ID: record.ID, AccountID: record.AccountID, OAuthProfile: record.OAuthProfile,
		Status: record.Status, Stage: record.Stage, Error: record.Error, Attempt: record.Attempt,
		CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt, FinishedAt: record.FinishedAt}
}

func hashSIWCReauthCredentials(credentials map[string]any) (string, error) {
	payload, err := json.Marshal(credentials)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func (s *OpenAISIWCReauthService) CreateTask(ctx context.Context, accountID int64) (*OpenAISIWCTask, error) {
	if s == nil || s.tasks == nil || s.credentialRepo == nil || s.siwc == nil {
		return nil, infraerrors.ServiceUnavailable("OPENAI_REAUTH_UNAVAILABLE", "SIWC authorization queue is unavailable")
	}
	if strings.TrimSpace(s.workerToken) == "" {
		return nil, infraerrors.ServiceUnavailable("OPENAI_REAUTH_WORKER_TOKEN_REQUIRED", "Configure OPENAI_REAUTH_WORKER_TOKEN before using automatic SIWC authorization")
	}
	if _, err := s.siwc.accountFor(ctx, accountID); err != nil {
		return nil, err
	}
	stored, err := s.credentialRepo.GetCredentialConfig(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if stored == nil || stored.PasswordCiphertext == "" || stored.TOTPSecretCiphertext == "" {
		return nil, infraerrors.BadRequest("OPENAI_REAUTH_CONFIG_REQUIRED", "Save the account password and TOTP before automatic SIWC authorization")
	}
	account, err := s.siwc.accountFor(ctx, accountID)
	if err != nil {
		return nil, err
	}
	expectedHash, err := hashSIWCReauthCredentials(account.Credentials)
	if err != nil {
		return nil, err
	}
	auth, err := s.siwc.BeginSIWCAuthorization(ctx, accountID)
	if err != nil {
		return nil, err
	}
	record, err := s.tasks.CreateSIWCTask(ctx, accountID, expectedHash, auth.SessionID)
	if err != nil {
		s.siwc.oauth.sessionStore.Delete(auth.SessionID)
		return nil, err
	}
	if s.worker != nil {
		s.worker.Ensure()
	}
	return safeSIWCReauthTask(record), nil
}

func (s *OpenAISIWCReauthService) SIWCStatus(ctx context.Context, accountID int64) (*OpenAISIWCStatus, error) {
	status, err := s.siwc.SIWCStatus(ctx, accountID)
	if err != nil {
		return nil, err
	}
	record, err := s.tasks.GetLatestSIWCTask(ctx, accountID)
	if err != nil {
		return nil, err
	}
	status.Task = safeSIWCReauthTask(record)
	return status, nil
}

func (s *OpenAISIWCReauthService) ClaimTask(ctx context.Context, workerID string) (*OpenAISIWCReauthClaim, error) {
	workerID = strings.TrimSpace(workerID)
	if workerID == "" || len(workerID) > 128 {
		return nil, infraerrors.BadRequest("OPENAI_REAUTH_WORKER_ID_INVALID", "worker id is required")
	}
	record, err := s.tasks.ClaimNextSIWCTask(ctx, workerID, 30*time.Minute)
	if err != nil || record == nil {
		return nil, err
	}
	account, err := s.siwc.accountFor(ctx, record.AccountID)
	if err != nil {
		_ = s.tasks.MarkSIWCFailed(ctx, record.ID, workerID, "account is no longer eligible")
		return nil, nil
	}
	stored, err := s.credentialRepo.GetCredentialConfig(ctx, record.AccountID)
	if err != nil || stored == nil {
		_ = s.tasks.MarkSIWCFailed(ctx, record.ID, workerID, "re-login configuration is missing")
		return nil, nil
	}
	password, err := s.siwc.encryptor.Decrypt(stored.PasswordCiphertext)
	if err != nil {
		_ = s.tasks.MarkSIWCFailed(ctx, record.ID, workerID, "password decryption failed")
		return nil, nil
	}
	totp, err := s.siwc.encryptor.Decrypt(stored.TOTPSecretCiphertext)
	if err != nil {
		_ = s.tasks.MarkSIWCFailed(ctx, record.ID, workerID, "TOTP decryption failed")
		return nil, nil
	}
	proxy, err := s.siwc.reauthProxyURL(ctx, account.ProxyID)
	if err != nil {
		return nil, err
	}
	session, ok := s.siwc.oauth.sessionStore.Get(record.AuthSessionID)
	if !ok {
		_ = s.tasks.MarkSIWCFailed(ctx, record.ID, workerID, "authorization session expired")
		return nil, nil
	}
	authURL, err := s.siwcAuthorizationURL(session, account)
	if err != nil {
		return nil, err
	}
	return &OpenAISIWCReauthClaim{OAuthProfile: "siwc", ExpectedWorkspace: account.GetCredential("chatgpt_account_id"),
		TaskID: record.ID, AccountID: record.AccountID, LoginEmail: stored.LoginEmail, CredentialMode: "password_totp",
		Engine: "local_worker", Password: password, TOTPSecret: totp, AuthURL: authURL, ProxyURL: proxy}, nil
}

func (s *OpenAISIWCReauthService) siwcAuthorizationURL(session *openai.OAuthSession, account *Account) (string, error) {
	hint := ""
	if session.SIWCPreviousGrant != "" {
		plain, err := s.siwc.encryptor.Decrypt(session.SIWCPreviousGrant)
		if err != nil {
			return "", err
		}
		var previous siwcGrant
		if err := json.Unmarshal([]byte(plain), &previous); err != nil {
			return "", err
		}
		hint = previous.IDToken
	}
	return openai.BuildSIWCAuthorizationURL(session.State, openai.GenerateCodeChallenge(session.CodeVerifier), session.SIWCNonce, session.SIWCHostID, session.ClientID, hint, account.GetCredential("email")), nil
}

func (s *OpenAISIWCReauthService) SubmitCallback(ctx context.Context, taskID int64, workerID, callback string) (*OpenAISIWCTask, error) {
	record, started, err := s.tasks.BeginSIWCCallback(ctx, taskID, strings.TrimSpace(workerID))
	if err != nil || record == nil {
		return nil, infraerrors.Conflict("OPENAI_REAUTH_TASK_NOT_ACTIVE", "authorization task is no longer active")
	}
	if !started {
		return safeSIWCReauthTask(record), nil
	}
	account, err := s.siwc.accountFor(ctx, record.AccountID)
	if err != nil {
		_ = s.tasks.MarkSIWCFailed(ctx, taskID, workerID, "account is no longer eligible")
		return nil, err
	}
	currentHash, err := hashSIWCReauthCredentials(account.Credentials)
	if err != nil || subtle.ConstantTimeCompare([]byte(currentHash), []byte(record.ExpectedCredentialsHash)) != 1 {
		_ = s.tasks.MarkSIWCFailed(ctx, taskID, workerID, "account credentials changed during authorization")
		return nil, infraerrors.Conflict("OPENAI_REAUTH_ACCOUNT_CHANGED", "account credentials changed during authorization")
	}
	if err := s.siwc.CompleteSIWCAuthorization(ctx, record.AccountID, record.AuthSessionID, callback); err != nil {
		_ = s.tasks.MarkSIWCFailed(ctx, taskID, workerID, "SIWC authorization failed; retry or use browser authorization")
		return nil, err
	}
	if err := s.tasks.MarkSIWCSucceeded(ctx, taskID, workerID); err != nil {
		return nil, err
	}
	record, err = s.tasks.GetSIWCTask(ctx, taskID)
	return safeSIWCReauthTask(record), err
}

var siwcWorkerReasonPattern = regexp.MustCompile(`^[a-zA-Z0-9_ .:=\-]{1,160}$`)

func sanitizeSIWCWorkerReason(reason string) string {
	reason = strings.TrimSpace(reason)
	if siwcWorkerReasonPattern.MatchString(reason) {
		return reason
	}
	return "SIWC authorization failed"
}

func (s *OpenAISIWCReauthService) FailTask(ctx context.Context, taskID int64, workerID, reason string) error {
	return s.tasks.MarkSIWCFailed(ctx, taskID, strings.TrimSpace(workerID), sanitizeSIWCWorkerReason(reason))
}

func (s *OpenAISIWCReauthService) UpdateStage(ctx context.Context, taskID int64, workerID, stage string) error {
	switch stage {
	case "starting", "protocol_connecting", "email_submitted", "waiting_otp", "otp_submitted", "password_submitted", "mfa_submitted", "waiting_callback", "exchanging_token":
		return s.tasks.UpdateSIWCStage(ctx, taskID, strings.TrimSpace(workerID), stage)
	default:
		return infraerrors.BadRequest("OPENAI_REAUTH_STAGE_INVALID", "invalid worker stage")
	}
}

func (s *OpenAISIWCReauthService) Task(ctx context.Context, taskID int64) (*OpenAISIWCTask, error) {
	record, err := s.tasks.GetSIWCTask(ctx, taskID)
	if record == nil {
		return nil, errors.New("authorization task not found")
	}
	return safeSIWCReauthTask(record), err
}
