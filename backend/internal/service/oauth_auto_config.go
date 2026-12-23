package service

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
)

const SettingKeyOAuthAutoConfig = "smart_ops_oauth_auto_config"

type OAuthAutoConfig struct {
	AutoProxyEnabled bool                       `json:"auto_proxy_enabled"`
	StaticProxyIDs   []int64                    `json:"static_proxy_ids"`
	ExcelBPS         ExcelBPSDefaults           `json:"excel_bps"`
	UpdatedAt        time.Time                  `json:"updated_at"`
	Enabled          bool                       `json:"enabled"`
	Platform         string                     `json:"platform"`
	GroupIDs         []int64                    `json:"group_ids"`
	UpgradeGroupIDs  []int64                    `json:"upgrade_group_ids"`
	Revision         string                     `json:"revision"`
	Other            map[string]json.RawMessage `json:"-"`
}

func (c *OAuthAutoConfig) UnmarshalJSON(data []byte) error {
	type configJSON OAuthAutoConfig
	decoded := configJSON(DefaultOAuthAutoConfig())
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, key := range []string{"auto_proxy_enabled", "static_proxy_ids", "excel_bps", "updated_at", "enabled", "platform", "group_ids", "upgrade_group_ids", "revision"} {
		delete(fields, key)
	}
	decoded.Other = fields
	*c = OAuthAutoConfig(decoded)
	return nil
}

func (c OAuthAutoConfig) MarshalJSON() ([]byte, error) {
	type configJSON OAuthAutoConfig
	raw, err := json.Marshal(configJSON(c))
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	for key, value := range c.Other {
		if _, exists := fields[key]; !exists {
			fields[key] = value
		}
	}
	return json.Marshal(fields)
}

func DefaultOAuthAutoConfig() OAuthAutoConfig {
	return OAuthAutoConfig{
		ExcelBPS: DefaultExcelBPSDefaults(), Platform: PlatformOpenAI,
		GroupIDs: []int64{}, UpgradeGroupIDs: []int64{}, StaticProxyIDs: []int64{},
	}
}

func ValidateOAuthAutoConfig(c OAuthAutoConfig) error {
	if err := validateInitialProxyPool(c); err != nil {
		return err
	}
	return validateExcelBPSDefaults(c.ExcelBPS)
}

func GetOAuthAutoConfig(ctx context.Context, repo SettingRepository) (OAuthAutoConfig, error) {
	c := DefaultOAuthAutoConfig()
	if repo == nil {
		return c, nil
	}
	raw, err := repo.GetValue(ctx, SettingKeyOAuthAutoConfig)
	if errors.Is(err, ErrSettingNotFound) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return c, err
		}
	}
	return c, ValidateOAuthAutoConfig(c)
}

func (s *SettingService) GetOAuthAutoConfig(ctx context.Context) (OAuthAutoConfig, error) {
	if s == nil {
		return DefaultOAuthAutoConfig(), nil
	}
	return GetOAuthAutoConfig(ctx, s.settingRepo)
}

type AccountOpsRepository interface{}
type accountOpsEmailSender interface{}

type AccountOpsService struct {
	settings     SettingRepository
	autoGroups   GroupRepository
	autoConfigMu sync.Mutex
}

func NewAccountOpsService(settings SettingRepository, _ AccountOpsRepository, _ accountOpsEmailSender) *AccountOpsService {
	return &AccountOpsService{settings: settings}
}

func (s *AccountOpsService) GetOAuthAutoConfig(ctx context.Context) (OAuthAutoConfig, error) {
	return GetOAuthAutoConfig(ctx, s.settings)
}

func (s *AccountOpsService) SaveOAuthAutoConfig(ctx context.Context, c OAuthAutoConfig) (OAuthAutoConfig, error) {
	s.autoConfigMu.Lock()
	defer s.autoConfigMu.Unlock()
	if err := ValidateOAuthAutoConfig(c); err != nil {
		return c, err
	}
	if c.ExcelBPS.AutoMoveOn403 {
		validator := &adminServiceImpl{groupRepo: s.autoGroups}
		if err := validator.validateExcelBPS403GroupSettings(ctx, &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Extra: c.ExcelBPS.extra()}); err != nil {
			return c, err
		}
	}
	expectedRevision := c.Revision
	c.Revision = uuid.NewString()
	c.UpdatedAt = time.Now().UTC()
	raw, err := json.Marshal(c)
	if err != nil {
		return c, err
	}
	if cas, ok := s.settings.(interface {
		CompareAndSetOAuthAutoConfig(context.Context, string, string) error
	}); ok {
		err = cas.CompareAndSetOAuthAutoConfig(ctx, string(raw), expectedRevision)
	} else {
		current, readErr := GetOAuthAutoConfig(ctx, s.settings)
		if readErr != nil {
			return c, readErr
		}
		if current.Revision != expectedRevision {
			return c, infraerrors.Conflict("AUTO_CONFIG_CONFLICT", "automatic configuration changed; reload before saving")
		}
		err = s.settings.Set(ctx, SettingKeyOAuthAutoConfig, string(raw))
	}
	return c, err
}

func (s *adminServiceImpl) ApplyOAuthAutoConfig(_ context.Context, _ *CreateAccountInput) error {
	return nil
}
