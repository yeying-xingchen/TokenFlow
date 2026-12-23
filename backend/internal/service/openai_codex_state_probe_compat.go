package service

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
)

func jsonString(value string) string {
	data, err := json.Marshal(value)
	if err != nil {
		return `""`
	}
	return string(data)
}

func applyOpenAICodexTicketHarvestIdentity(headers http.Header, _ string) {
	ensureCodexIdentityHeaders(headers)
	enforceCodexIdentityHeaders(headers)
}

type oauthMaintenanceProxyResolver interface {
	ResolveOAuthMaintenanceProxy(context.Context, *Account) (string, bool, error)
}

func requiredOAuthMaintenanceProxy(ctx context.Context, account *Account, source any) (string, bool, error) {
	if account == nil || account.Platform != PlatformOpenAI || account.Type != AccountTypeOAuth {
		return "", false, nil
	}
	if resolver, ok := source.(oauthMaintenanceProxyResolver); ok {
		return resolver.ResolveOAuthMaintenanceProxy(ctx, account)
	}
	return "", false, nil
}

func (s *OpenAIGatewayService) openAICodexTicketOutboundModel(account *Account, model string, compact bool) string {
	return resolveOpenAIAccountUpstreamModelForRequest(account, model, compact)
}

func isOpenAICodexTicketAccount(account *Account, upstreamModels ...string) bool {
	if account == nil || account.IsSIWCEnabled() || account.RequireInitialProxy() || !account.IsOpenAIOAuthLike() || account.IsShadow() || account.isExcelBPSAllModelsEnabled() {
		return false
	}
	return len(upstreamModels) == 0 || !account.isExcelBPSUpstreamModelEnabled(upstreamModels[0])
}

func MergeOpenAICodexTicketExtra(extra, current map[string]any) map[string]any {
	result := maps.Clone(extra)
	for key := range result {
		if IsOpenAICodexTicketExtraKey(key) || key == ExcelBPSCredentialStateExtraKey {
			delete(result, key)
		}
	}
	for key, value := range current {
		if IsOpenAICodexTicketExtraKey(key) || key == ExcelBPSCredentialStateExtraKey {
			if result == nil {
				result = make(map[string]any)
			}
			result[key] = value
		}
	}
	return result
}

func replaceCodexWSAnchorCookie(headers http.Header, value string) {
	request := http.Request{Header: http.Header{"Cookie": []string{headers.Get("Cookie")}}}
	cookies := request.Cookies()
	found := false
	for _, cookie := range cookies {
		if cookie.Name == "__oailb" {
			cookie.Value = value
			found = true
		}
	}
	if !found {
		cookies = append(cookies, &http.Cookie{Name: "__oailb", Value: value})
	}
	pairs := make([]string, 0, len(cookies))
	for _, cookie := range cookies {
		pairs = append(pairs, cookie.Name+"="+cookie.Value)
	}
	headers.Set("Cookie", strings.Join(pairs, "; "))
}
