package service

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type siwcTestEncryptor struct{}

func (siwcTestEncryptor) Encrypt(plain string) (string, error) { return "ENC:" + plain, nil }
func (siwcTestEncryptor) Decrypt(ciphertext string) (string, error) {
	return strings.TrimPrefix(ciphertext, "ENC:"), nil
}

type siwcTestRepo struct {
	host, ciphertext string
	writes           int
}

func (r *siwcTestRepo) SIWCRegistration(_ context.Context, _ int64, host string) (string, string, error) {
	if r.host == "" {
		r.host = host
	}
	return r.host, r.ciphertext, nil
}
func (r *siwcTestRepo) GetSIWCCredentials(context.Context, int64) (string, error) {
	return r.ciphertext, nil
}
func (r *siwcTestRepo) SaveSIWCCredentials(_ context.Context, _ int64, _ map[string]any, expected, replacement string, _ bool) (bool, error) {
	if r.ciphertext != expected {
		return false, nil
	}
	r.writes++
	r.ciphertext = replacement
	return true, nil
}

type siwcTestClient struct {
	OpenAIOAuthClient
	calls  int
	issued string
	nonce  string
}

func (c *siwcTestClient) SIWCToken(_ context.Context, form url.Values, _, nonce string) (*openai.TokenResponse, *openai.SIWCIdentity, error) {
	c.calls++
	c.issued = form.Get("client_id")
	c.nonce = nonce
	token := &openai.TokenResponse{AccessToken: "opaque-siwc-access", RefreshToken: "siwc-refresh", IDToken: "verified-identity", Scope: openai.SIWCDirectScope, ExpiresIn: 3600}
	identity := &openai.SIWCIdentity{Email: "user@example.com"}
	identity.Subject = "subscriber"
	return token, identity, nil
}

func newSIWCTestService() (*OpenAISIWCService, *OpenAIOAuthService, *siwcTestRepo, *siwcTestClient, *Account) {
	account := Account{ID: 42, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"email": "user@example.com", "chatgpt_account_id": "acct-1", "chatgpt_user_id": "user-1", "access_token": "old-access"}, Extra: map[string]any{}}
	accounts := &stubOpenAIAccountRepo{accounts: []Account{account}}
	oauth := NewOpenAIOAuthService(nil, nil)
	repo := &siwcTestRepo{}
	client := &siwcTestClient{}
	oauth.oauthClient = client
	svc := NewOpenAISIWCService(accounts, nil, oauth, repo, siwcTestEncryptor{})
	return svc, oauth, repo, client, &accounts.accounts[0]
}

func TestSIWCBindingPreservesCodexAndReusesIssuedRegistration(t *testing.T) {
	svc, oauth, repo, client, account := newSIWCTestService()
	defer oauth.sessionStore.Stop()
	auth, err := svc.BeginSIWCAuthorization(context.Background(), 42)
	require.NoError(t, err)
	u, err := url.Parse(auth.AuthURL)
	require.NoError(t, err)
	wrong := "http://127.0.0.1:1455/auth/callback?code=code&state=wrong&client_id=issued"
	require.Error(t, svc.CompleteSIWCAuthorization(context.Background(), 42, auth.SessionID, wrong))
	require.Zero(t, client.calls)
	callback := "http://127.0.0.1:1455/auth/callback?code=code&state=" + url.QueryEscape(u.Query().Get("state")) + "&client_id=issued"
	require.NoError(t, svc.CompleteSIWCAuthorization(context.Background(), 42, auth.SessionID, callback))
	require.Equal(t, "issued", client.issued)
	require.Equal(t, u.Query().Get("nonce"), client.nonce)
	require.Equal(t, "old-access", account.Credentials["access_token"])
	require.Equal(t, 1, repo.writes)
	require.Error(t, svc.CompleteSIWCAuthorization(context.Background(), 42, auth.SessionID, callback))
	require.Equal(t, 1, client.calls)
	again, err := svc.BeginSIWCAuthorization(context.Background(), 42)
	require.NoError(t, err)
	next, err := url.Parse(again.AuthURL)
	require.NoError(t, err)
	require.Equal(t, "issued", next.Query().Get("client_id"))
	require.Equal(t, u.Query().Get("ext_agent_host_id"), next.Query().Get("ext_agent_host_id"))
	require.Empty(t, next.Query().Get("agent_name_hint"))
}

func TestSIWCBoundSessionCannotUseGenericExchange(t *testing.T) {
	svc, oauth, _, _, _ := newSIWCTestService()
	defer oauth.sessionStore.Stop()
	auth, err := svc.BeginSIWCAuthorization(context.Background(), 42)
	require.NoError(t, err)
	u, err := url.Parse(auth.AuthURL)
	require.NoError(t, err)
	_, err = oauth.ExchangeCode(context.Background(), &OpenAIExchangeCodeInput{SessionID: auth.SessionID, Code: "code", State: u.Query().Get("state")})
	require.Error(t, err)
}

func TestSIWCRequestUsesOfficialEndpointWithoutCodexSecrets(t *testing.T) {
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/responses", nil)
	ctx.Request.Header.Set("Cookie", "must-not-forward")
	ctx.Request.Header.Set("X-Codex-Turn-State", "must-not-forward")
	service := &OpenAIGatewayService{}
	req, err := service.buildSIWCRequest(context.Background(), ctx, []byte(`{"model":"gpt-6.1-sol","stream":false,"store":true,"previous_response_id":"old","input":[{"role":"system","content":"rules"}],"tools":[{"type":"function","name":"local","parameters":{"type":"object"}}]}`), "siwc-access")
	require.NoError(t, err)
	require.Equal(t, "https://api.openai.com/v1/responses", req.URL.String())
	require.Equal(t, "Bearer siwc-access", req.Header.Get("Authorization"))
	require.Empty(t, req.Header.Get("Cookie"))
	require.Empty(t, req.Header.Get("X-Codex-Turn-State"))
	var payload map[string]any
	require.NoError(t, json.NewDecoder(req.Body).Decode(&payload))
	require.Equal(t, true, payload["stream"])
	require.Equal(t, false, payload["store"])
	require.NotContains(t, payload, "previous_response_id")
	normalized, err := normalizeSIWCBody([]byte(`{"input":[{"role":"system","content":"rules"}]}`))
	require.NoError(t, err)
	require.Equal(t, "developer", gjson.GetBytes(normalized, "input.0.role").String())
	_, err = normalizeSIWCBody([]byte(`{"tools":[{"type":"tool_search"}]}`))
	require.Error(t, err)
	ctx.Request = httptest.NewRequest("POST", "/v1/responses/compact", nil)
	_, err = service.buildSIWCRequest(context.Background(), ctx, []byte(`{}`), "siwc-access")
	require.Error(t, err)
}

func TestSIWCSelectionDisablesOtherProtocolCapabilities(t *testing.T) {
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Extra: map[string]any{OpenAISIWCEnabledKey: true, "openai_oauth_responses_websockets_v2_enabled": true}}
	require.True(t, account.IsSIWCEnabled())
	require.False(t, account.UsesOpenAICodexProtocol())
	require.False(t, account.IsOpenAIResponsesWebSocketV2Enabled())
	require.True(t, shouldEstimateOpenAIInputTokensLocally(account))
	account.Extra[OpenAISIWCEnabledKey] = false
	require.True(t, account.UsesOpenAICodexProtocol())
}

func TestSIWCRefreshAnd401MarkerLeaveCodexGrantUnchanged(t *testing.T) {
	svc, oauth, repo, client, account := newSIWCTestService()
	defer oauth.sessionStore.Stop()
	expired := siwcGrant{AccessToken: "expired-access", RefreshToken: "rotating-refresh", ClientID: "issued", Subject: "subscriber", Email: "user@example.com", Workspace: "acct-1", Scope: openai.SIWCDirectScope, ExpiresAt: time.Now().Add(-time.Minute).Unix()}
	raw, err := json.Marshal(expired)
	require.NoError(t, err)
	repo.ciphertext = "ENC:" + string(raw)
	token, err := svc.SIWCAccessToken(context.Background(), account, nil)
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.Equal(t, 1, client.calls)
	require.Equal(t, "old-access", account.Credentials["access_token"])
	svc.rejectSIWCAccessToken(context.Background(), account, "stale-request-token", nil)
	_, saved, err := svc.readSIWCGrant(context.Background(), 42)
	require.NoError(t, err)
	require.Positive(t, saved.ExpiresAt)
	svc.rejectSIWCAccessToken(context.Background(), account, token, nil)
	_, saved, err = svc.readSIWCGrant(context.Background(), 42)
	require.NoError(t, err)
	require.Zero(t, saved.ExpiresAt)
	require.Equal(t, "siwc-refresh", saved.RefreshToken)
	require.Equal(t, "old-access", account.Credentials["access_token"])
}
