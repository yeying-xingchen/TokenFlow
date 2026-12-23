package service

import (
	"errors"
	"strings"
)

const (
	openAICodexTicketExtraKeyPrefix = "codex_turn_ticket:"
	OpenAICodexSkipHarvestExtraKey  = "codex_skip_harvest"
)

var ErrOpenAICodexTicketUnavailable = errors.New("codex turn-state ticket unavailable")

func IsOpenAICodexTicketExtraKey(key string) bool {
	return strings.HasPrefix(key, openAICodexTicketExtraKeyPrefix)
}

func IsOpenAICodexTicketPrivateExtraKey(key string) bool {
	return IsOpenAICodexTicketExtraKey(key) || key == "codex_harvest_proxy_url"
}

func denyOpenAITicket() error {
	return ErrOpenAICodexTicketUnavailable
}

func (s *OpenAIGatewayService) openAICodexTicketBlocksAccount(_ *Account, _ string) bool {
	return false
}
