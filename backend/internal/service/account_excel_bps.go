package service

import (
	"context"
	"strings"
)

// IsExcelBPSEnabled routes an existing ChatGPT OAuth account to the Excel gateway.
// Credentials and refresh remain on the original account; no sidecar is involved.
func (a *Account) IsExcelBPSEnabled() bool {
	if a.IsSIWCEnabled() {
		return false
	}
	if a == nil || a.Platform != PlatformOpenAI || a.Type != AccountTypeOAuth || a.IsShadow() || a.IsOpenAIAgentIdentity() || a.IsOpenAIPersonalAccessToken() {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(a.GetCredential("plan_type")), "free") {
		return false
	}
	enabled, _ := a.Extra["openai_excel_bps"].(bool)
	return enabled && a.Extra[ExcelBPSAuthorizationPendingKey] != true
}

const ExcelBPSAuthorizationPendingKey = "openai_excel_bps_authorization_pending"
const ExcelBPSIgnoreEncryptedContentKey = "openai_excel_bps_ignore_encrypted_content"

// IsExcelBPSIgnoreEncryptedContentEnabled opts into replacing ciphertext that
// BPS cannot forward with an omission notice instead of rejecting the request.
func (a *Account) IsExcelBPSIgnoreEncryptedContentEnabled() bool {
	if !a.IsExcelBPSEnabled() {
		return false
	}
	enabled, _ := a.Extra[ExcelBPSIgnoreEncryptedContentKey].(bool)
	return enabled
}

func (a *Account) IsExcelBPSMihomoEnabled() bool {
	if a.RequireInitialProxy() {
		return false
	}
	if !a.IsExcelBPSEnabled() {
		return false
	}
	enabled, _ := a.Extra["openai_excel_bps_mihomo"].(bool)
	return enabled
}

const ExcelBPSProxySourceKey = "openai_excel_bps_proxy_source"

const (
	ExcelBPSProxySourceMihomo = "mihomo"
	ExcelBPSProxySourceIPPool = "ip_pool"
)

func (a *Account) ExcelBPSProxySource() string {
	if !a.IsExcelBPSMihomoEnabled() {
		return ""
	}
	source, _ := a.Extra[ExcelBPSProxySourceKey].(string)
	if source == ExcelBPSProxySourceIPPool {
		return ExcelBPSProxySourceIPPool
	}
	return ExcelBPSProxySourceMihomo
}

func (a *Account) IsExcelBPSCacheCreationAsInputEnabled() bool {
	if !a.IsExcelBPSEnabled() {
		return false
	}
	enabled, _ := a.Extra["openai_excel_bps_cache_creation_as_input"].(bool)
	return enabled
}

func (a *Account) IsExcelBPSAutoDisableOn403Enabled() bool {
	if !a.IsExcelBPSEnabled() {
		return false
	}
	enabled, _ := a.Extra["openai_excel_bps_auto_disable_on_403"].(bool)
	return enabled
}

func (a *Account) isExcelBPSAllModelsEnabled() bool {
	if !a.IsExcelBPSEnabled() {
		return false
	}
	_, scoped := a.Extra["openai_excel_bps_models"]
	return !scoped
}

func (a *Account) IsExcelBPSEnabledForModel(requestedModel string) bool {
	if !a.IsExcelBPSEnabled() {
		return false
	}
	return a.isExcelBPSUpstreamModelEnabled(a.GetMappedModel(requestedModel))
}

func (a *Account) IsExcelBPSImagesEnabledForModel(requestedModel string) bool {
	if !a.IsExcelBPSEnabled() || a.isExcelBPSAllModelsEnabled() {
		return false
	}
	model := a.GetMappedModel(requestedModel)
	return usesCodexDirectImages(model) && excelBPSImagesSupportedModel(model) && a.isExcelBPSUpstreamModelEnabled(model)
}

func (a *Account) isExcelBPSUpstreamModelEnabled(model string) bool {
	if !a.IsExcelBPSEnabled() {
		return false
	}
	raw, scoped := a.Extra["openai_excel_bps_models"]
	if !scoped {
		return true
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return false
	}
	switch models := raw.(type) {
	case []string:
		for _, selected := range models {
			if strings.TrimSpace(selected) == model {
				return true
			}
		}
	case []any:
		for _, selected := range models {
			if name, ok := selected.(string); ok && strings.TrimSpace(name) == model {
				return true
			}
		}
	}
	return false
}

type AccountExcelBPSGroupRepository interface {
	MoveExcelBPSOn403(context.Context, *Account) (bool, error)
}

type AccountExcelBPSRepository interface {
	DisableExcelBPSOn403(context.Context, *Account) (bool, error)
}
