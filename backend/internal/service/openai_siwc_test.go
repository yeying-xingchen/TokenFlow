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
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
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

// siwcProxyRepoStub 只实现 SIWC 授权代理解析需要的 GetByID，其余方法保持默认 panic。
type siwcProxyRepoStub struct {
	proxies map[int64]*Proxy
	seen    []int64
}

func (r *siwcProxyRepoStub) Create(context.Context, *Proxy) error { panic("unexpected Create") }
func (r *siwcProxyRepoStub) ListByIDs(context.Context, []int64) ([]Proxy, error) {
	panic("unexpected ListByIDs")
}
func (r *siwcProxyRepoStub) Update(context.Context, *Proxy) error { panic("unexpected Update") }
func (r *siwcProxyRepoStub) Delete(context.Context, int64) error  { panic("unexpected Delete") }
func (r *siwcProxyRepoStub) List(context.Context, pagination.PaginationParams) ([]Proxy, *pagination.PaginationResult, error) {
	panic("unexpected List")
}
func (r *siwcProxyRepoStub) ListWithFilters(context.Context, pagination.PaginationParams, string, string, string) ([]Proxy, *pagination.PaginationResult, error) {
	panic("unexpected ListWithFilters")
}
func (r *siwcProxyRepoStub) ListWithFiltersAndAccountCount(context.Context, pagination.PaginationParams, string, string, string) ([]ProxyWithAccountCount, *pagination.PaginationResult, error) {
	panic("unexpected ListWithFiltersAndAccountCount")
}
func (r *siwcProxyRepoStub) ListActive(context.Context) ([]Proxy, error) {
	panic("unexpected ListActive")
}
func (r *siwcProxyRepoStub) ListActiveWithAccountCount(context.Context) ([]ProxyWithAccountCount, error) {
	panic("unexpected ListActiveWithAccountCount")
}
func (r *siwcProxyRepoStub) ExistsByHostPortAuth(context.Context, string, int, string, string) (bool, error) {
	panic("unexpected ExistsByHostPortAuth")
}
func (r *siwcProxyRepoStub) CountAccountsByProxyID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *siwcProxyRepoStub) ListAccountSummariesByProxyID(context.Context, int64) ([]ProxyAccountSummary, error) {
	panic("unexpected ListAccountSummariesByProxyID")
}
func (r *siwcProxyRepoStub) SweepExpiredProxies(context.Context, time.Time) (int64, error) {
	panic("unexpected SweepExpiredProxies")
}
func (r *siwcProxyRepoStub) ListAllForFallback(context.Context) ([]Proxy, error) {
	panic("unexpected ListAllForFallback")
}
func (r *siwcProxyRepoStub) CountExpired(context.Context) (int64, error) {
	panic("unexpected CountExpired")
}
func (r *siwcProxyRepoStub) CountExpiringSoon(context.Context, time.Time) (int64, error) {
	panic("unexpected CountExpiringSoon")
}

func (r *siwcProxyRepoStub) GetByID(_ context.Context, id int64) (*Proxy, error) {
	r.seen = append(r.seen, id)
	return r.proxies[id], nil
}

func siwcInt64Ptr(v int64) *int64 { return &v }

func newSIWCProxyTestService() (*OpenAISIWCService, *OpenAIOAuthService, *siwcProxyRepoStub, *Account, func()) {
	svc, oauth, _, _, account := newSIWCTestService()
	proxies := &siwcProxyRepoStub{proxies: map[int64]*Proxy{
		5: {ID: 5, Protocol: "http", Host: "account-proxy.example.com", Port: 8080},
		9: {ID: 9, Protocol: "socks5", Host: "siwc-proxy.example.com", Port: 1080, Username: "u", Password: "p"},
	}}
	svc.proxyRepo = proxies
	account.ProxyID = siwcInt64Ptr(5)
	return svc, oauth, proxies, account, oauth.sessionStore.Stop
}

func TestSIWCAuthorizationUsesDedicatedProxyOverride(t *testing.T) {
	svc, oauth, proxies, account, stop := newSIWCProxyTestService()
	defer stop()
	account.Extra[OpenAISIWCProxyKey] = float64(9)

	auth, err := svc.BeginSIWCAuthorization(context.Background(), 42)
	require.NoError(t, err)
	session, ok := oauth.sessionStore.Get(auth.SessionID)
	require.True(t, ok)
	require.Equal(t, "socks5://u:p@siwc-proxy.example.com:1080", session.ProxyURL)
	require.Equal(t, []int64{9}, proxies.seen)
}

func TestSIWCAuthorizationFallsBackToAccountProxy(t *testing.T) {
	svc, oauth, proxies, _, stop := newSIWCProxyTestService()
	defer stop()

	auth, err := svc.BeginSIWCAuthorization(context.Background(), 42)
	require.NoError(t, err)
	session, ok := oauth.sessionStore.Get(auth.SessionID)
	require.True(t, ok)
	require.Equal(t, "http://account-proxy.example.com:8080", session.ProxyURL)
	require.Equal(t, []int64{5}, proxies.seen)
}

func TestSIWCReauthClaimUsesDedicatedProxyOverride(t *testing.T) {
	svc, _, _, account, stop := newSIWCProxyTestService()
	defer stop()
	account.Extra[OpenAISIWCProxyKey] = float64(9)
	credentials := &twoFACredentialRepo{saved: &OpenAIReloginStoredCredentials{AccountID: 42, LoginEmail: "user@example.com", PasswordCiphertext: "ENC:password", TOTPSecretCiphertext: "ENC:totp"}}
	reauth := NewOpenAISIWCReauthService(svc, &siwcReauthTaskRepo{}, credentials, nil, "worker-token")

	_, err := reauth.CreateTask(context.Background(), 42)
	require.NoError(t, err)
	claim, err := reauth.ClaimTask(context.Background(), "worker-1")
	require.NoError(t, err)
	require.Equal(t, "socks5://u:p@siwc-proxy.example.com:1080", claim.ProxyURL)
}

func TestNormalizeOpenAISIWCProxyExtra(t *testing.T) {
	cases := []struct {
		name        string
		platform    string
		accountType string
		extra       map[string]any
		want        map[string]any
		wantErr     bool
	}{
		{"keeps override for eligible account", PlatformOpenAI, AccountTypeOAuth, map[string]any{OpenAISIWCProxyKey: float64(9)}, map[string]any{OpenAISIWCProxyKey: int64(9)}, false},
		{"rejects non-positive id", PlatformOpenAI, AccountTypeOAuth, map[string]any{OpenAISIWCProxyKey: 0}, nil, true},
		{"rejects non-numeric id", PlatformOpenAI, AccountTypeOAuth, map[string]any{OpenAISIWCProxyKey: "proxy"}, nil, true},
		{"drops override when type loses eligibility", PlatformOpenAI, AccountTypeAPIKey, map[string]any{OpenAISIWCProxyKey: int64(9)}, map[string]any{}, false},
		{"explicit null clears the override", PlatformOpenAI, AccountTypeOAuth, map[string]any{OpenAISIWCProxyKey: nil}, map[string]any{}, false},
		{"missing key is a no-op", PlatformOpenAI, AccountTypeOAuth, map[string]any{"other": true}, map[string]any{"other": true}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeOpenAISIWCProxyExtra(tc.platform, tc.accountType, tc.extra)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}
