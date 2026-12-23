package service

import "context"

type accountTokenGuardV2TestSettings struct{ raw string }

func (s *accountTokenGuardV2TestSettings) GetValue(_ context.Context, key string) (string, error) {
	if s.raw == "" || key == openAIOAuthReauthRuntimeSettingsKey {
		return "", ErrSettingNotFound
	}
	return s.raw, nil
}
func (s *accountTokenGuardV2TestSettings) Set(_ context.Context, _ string, value string) error {
	s.raw = value
	return nil
}

type accountOpsSettingsStub struct {
	SettingRepository
	raw string
}

func (s *accountOpsSettingsStub) GetValue(context.Context, string) (string, error) { return s.raw, nil }
func (s *accountOpsSettingsStub) Set(_ context.Context, _ string, value string) error {
	s.raw = value
	return nil
}

type autoConfigGroups struct {
	GroupRepository
	group *Group
	err   error
}

func (s autoConfigGroups) GetByID(context.Context, int64) (*Group, error) { return s.group, s.err }

type liveMaintenanceProxyStub struct {
	ProxyRepository
	err      error
	required bool
	url      string
	calls    int
}

func (p *liveMaintenanceProxyStub) ResolveOAuthMaintenanceProxy(context.Context, *Account) (string, bool, error) {
	p.calls++
	return p.url, p.required, p.err
}

type oauthRequestProxyRepo struct {
	ProxyRepository
	proxies map[int64]*Proxy
}

func (r *oauthRequestProxyRepo) GetByID(_ context.Context, id int64) (*Proxy, error) {
	return r.proxies[id], nil
}

func initialProxyAccountFixture() *Account {
	id := int64(41)
	return &Account{ID: 5, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true,
		ProxyID: &id, Proxy: &Proxy{ID: id, Host: "192.0.2.41", Port: 8080, Protocol: "http", Status: StatusActive},
		Credentials: map[string]any{"refresh_token": "synthetic"}, Extra: map[string]any{OAuthInitialProxyRequiredExtraKey: true}}
}

func pelicanPlan() *ScheduledTestPlan {
	return &ScheduledTestPlan{
		ID: 1, AccountID: 42, ModelID: "gpt-6-astra", CronExpression: "*/30 * * * *",
		Enabled: true, MaxResults: 50,
		PelicanConfig: &PelicanTestConfig{Prompt: "draw a pelican", ReasoningEffort: "medium", ParallelCount: 2},
	}
}

func stateProbePlanConfig() *PelicanTestConfig {
	return &PelicanTestConfig{QuestionKind: OpenAICodexStateProbeQuestionKind, ReasoningEffort: "medium", ParallelCount: 1}
}

func stateProbeTestService(upstream *stateProbeUpstream) *AccountTestService {
	return &AccountTestService{
		accountRepo:          &stateProbeAccountRepo{account: stateProbeAccount()},
		openaiGatewayService: &OpenAIGatewayService{httpUpstream: upstream},
	}
}
