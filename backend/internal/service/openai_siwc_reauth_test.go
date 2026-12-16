package service

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type siwcReauthTaskRepo struct{ record *OpenAISIWCReauthTaskRecord }

func (r *siwcReauthTaskRepo) CreateSIWCTask(_ context.Context, accountID int64, hash, session string) (*OpenAISIWCReauthTaskRecord, error) {
	r.record = &OpenAISIWCReauthTaskRecord{ID: 7, AccountID: accountID, Status: "queued", Stage: "queued", ExpectedCredentialsHash: hash, AuthSessionID: session, OAuthProfile: "siwc", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	return r.record, nil
}
func (r *siwcReauthTaskRepo) GetLatestSIWCTask(context.Context, int64) (*OpenAISIWCReauthTaskRecord, error) {
	return r.record, nil
}
func (r *siwcReauthTaskRepo) GetSIWCTask(context.Context, int64) (*OpenAISIWCReauthTaskRecord, error) {
	return r.record, nil
}
func (r *siwcReauthTaskRepo) ClaimNextSIWCTask(_ context.Context, workerID string, _ time.Duration) (*OpenAISIWCReauthTaskRecord, error) {
	r.record.WorkerID = workerID
	r.record.Status = "running"
	r.record.Stage = "starting"
	r.record.Attempt++
	return r.record, nil
}
func (r *siwcReauthTaskRepo) BeginSIWCCallback(_ context.Context, _ int64, _ string) (*OpenAISIWCReauthTaskRecord, bool, error) {
	r.record.Status = "callback_processing"
	r.record.Stage = "exchanging_token"
	return r.record, true, nil
}
func (r *siwcReauthTaskRepo) UpdateSIWCStage(_ context.Context, _ int64, _, stage string) error {
	r.record.Stage = stage
	return nil
}
func (r *siwcReauthTaskRepo) MarkSIWCSucceeded(_ context.Context, _ int64, _ string) error {
	r.record.Status = "succeeded"
	r.record.Stage = "succeeded"
	return nil
}
func (r *siwcReauthTaskRepo) MarkSIWCFailed(_ context.Context, _ int64, _, reason string) error {
	r.record.Status = "failed"
	r.record.Stage = "failed"
	r.record.Error = reason
	return nil
}

func TestSIWCAutomaticAuthorizationCompletePipeline(t *testing.T) {
	siwc, oauth, _, _, account := newSIWCTestService()
	defer oauth.sessionStore.Stop()
	credentials := &twoFACredentialRepo{saved: &OpenAIReloginStoredCredentials{AccountID: 42, LoginEmail: "user@example.com", PasswordCiphertext: "ENC:password", TOTPSecretCiphertext: "ENC:totp"}}
	tasks := &siwcReauthTaskRepo{}
	reauth := NewOpenAISIWCReauthService(siwc, tasks, credentials, nil, "worker-token")
	task, err := reauth.CreateTask(context.Background(), 42)
	require.NoError(t, err)
	require.Equal(t, "queued", task.Status)
	require.Equal(t, "siwc", task.OAuthProfile)

	claim, err := reauth.ClaimTask(context.Background(), "worker-1")
	require.NoError(t, err)
	require.Equal(t, "password", claim.Password)
	require.Equal(t, "totp", claim.TOTPSecret)
	require.Equal(t, "password_totp", claim.CredentialMode)
	require.Equal(t, "acct-1", claim.ExpectedWorkspace)
	authURL, err := url.Parse(claim.AuthURL)
	require.NoError(t, err)
	require.Equal(t, "dynamic_agent_client", authURL.Query().Get("client_id"))
	require.NotEmpty(t, authURL.Query().Get("state"))

	callback := "http://127.0.0.1:1455/auth/callback?code=code&state=" + url.QueryEscape(authURL.Query().Get("state")) + "&client_id=issued"
	completed, err := reauth.SubmitCallback(context.Background(), claim.TaskID, claimWorkerID(claim), callback)
	require.NoError(t, err)
	require.Equal(t, "succeeded", completed.Status)
	status, err := reauth.SIWCStatus(context.Background(), 42)
	require.NoError(t, err)
	require.True(t, status.Bound)
	require.Equal(t, "succeeded", status.Task.Status)
	require.Equal(t, "old-access", account.Credentials["access_token"])
}

func claimWorkerID(_ *OpenAISIWCReauthClaim) string { return "worker-1" }

func TestSIWCAutomaticAuthorizationRequiresSavedCredentials(t *testing.T) {
	siwc, oauth, _, _, _ := newSIWCTestService()
	defer oauth.sessionStore.Stop()
	reauth := NewOpenAISIWCReauthService(siwc, &siwcReauthTaskRepo{}, &twoFACredentialRepo{}, nil, "worker-token")
	_, err := reauth.CreateTask(context.Background(), 42)
	require.Error(t, err)
}
