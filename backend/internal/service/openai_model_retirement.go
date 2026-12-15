package service

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Keep the client-visible name and the actual destination separate. An old
// group, account mapping or channel alias must not re-enable a retired model.
func retiredDestination(account *Account, requested, target string) bool {
	return account != nil && (account.IsCNProvider() || domain.IsRetiredModel(requested) || (target != requested && domain.IsRetiredModel(target)))
}

func rejectRetiredForward(c *gin.Context, account *Account, body []byte, defaultModel string, anthropic, compact bool) error {
	model := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	target := model
	if account != nil {
		if compact || account.IsOpenAIPassthroughEnabled() && !anthropic {
			target = resolveOpenAIAccountUpstreamModelForRequest(account, model, compact)
		} else {
			target = resolveOpenAIForwardModel(account, model, defaultModel)
		}
	}
	if !retiredDestination(account, model, target) {
		return nil
	}
	return writeRetiredModelError(c, anthropic)
}

func writeRetiredModelError(c *gin.Context, anthropic bool) error {
	const msg = "Model is no longer available"
	if c != nil && c.Writer != nil && !c.Writer.Written() {
		MarkOpsClientBusinessLimited(c, OpsClientBusinessLimitedReasonLocalModelConfiguration)
		if anthropic {
			writeAnthropicError(c, http.StatusNotFound, "not_found_error", msg)
		} else {
			writeChatCompletionsError(c, http.StatusNotFound, "model_not_found", msg)
		}
	}
	return errors.New(msg)
}

// GPT-5.5 retired from Codex with ChatGPT sign-in on 2026-10-14 at
// 19:00 UTC. API-key upstreams remain supported. Do not infer upstream
// eligibility from the API key a client uses to authenticate to this gateway.
// https://learn.chatgpt.com/docs/models#gpt-55-retirement
func isRetiredOpenAISubscriptionModel(account *Account, upstreamModel string) bool {
	if account == nil || !account.IsOpenAI() || (!account.IsOpenAIOAuthLike() && !account.IsShadow()) {
		return false
	}
	model := canonicalizeOpenAIModelAliasSpelling(upstreamModel)
	return model == "gpt-5.5" || strings.HasPrefix(model, "gpt-5.5-")
}

// Only remove entries blocked by retirement. Unknown models and other platforms
// retain their existing listing policy. An explicitly mapped replacement is
// allowed, but a public alias targeting retired GPT-5.5 is not.
func openAIModelRetiredForAccounts(accounts []Account, modelID string) bool {
	if domain.IsRetiredModel(modelID) {
		return true
	}
	retired := false
	for i := range accounts {
		account := &accounts[i]
		if !account.IsOpenAI() {
			continue
		}
		target := resolveOpenAIAccountUpstreamModelForRequest(account, modelID, false)
		if domain.IsRetiredModel(target) || isRetiredOpenAISubscriptionModel(account, target) {
			retired = true
		} else if account.IsModelSupported(modelID) {
			return false
		}
	}
	return retired
}

func filterRetiredOpenAIModelIDs(accounts []Account, models []string) []string {
	filtered := make([]string, 0, len(models))
	for _, model := range models {
		if !openAIModelRetiredForAccounts(accounts, model) {
			filtered = append(filtered, model)
		}
	}
	return filtered
}

// Entries must already use client-visible names, not raw upstream IDs. Resolve
// each public name exactly as routing does, after projection and before the
// final client ETag is calculated. Preserve unknown fields.
func filterRetiredOpenAIPublicModelsBody(body []byte, accounts []Account, codex bool) ([]byte, bool, error) {
	field, idField := "data", "id"
	if codex {
		field, idField = "models", "slug"
	}
	envelope, entries, err := modelCatalogEntries(body, field)
	if err != nil {
		return nil, false, err
	}
	filtered := make([]json.RawMessage, 0, len(entries))
	for _, raw := range entries {
		var entry map[string]json.RawMessage
		var id string
		if json.Unmarshal(raw, &entry) == nil {
			_ = json.Unmarshal(entry[idField], &id)
		}
		if !openAIModelRetiredForAccounts(accounts, id) {
			filtered = append(filtered, raw)
		}
	}
	if len(filtered) == len(entries) {
		return body, false, nil
	}
	envelope[field], err = json.Marshal(filtered)
	if err != nil {
		return nil, false, err
	}
	encoded, err := json.Marshal(envelope)
	return encoded, true, err
}

// Compact-only administrator mappings are evaluated against their actual
// target, without treating an old client-visible name as a retired target.
func supportsOpenAIRequestModel(account *Account, requestedModel string, requireCompact bool) bool {
	target := resolveOpenAIAccountUpstreamModelForRequest(account, requestedModel, requireCompact)
	if retiredDestination(account, requestedModel, target) || isRetiredOpenAISubscriptionModel(account, target) {
		return false
	}
	return account.isModelMappingSupported(requestedModel)
}
