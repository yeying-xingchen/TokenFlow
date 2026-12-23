package service

import (
	"context"
	"time"
)

const (
	AccountTokenGuardV2ProbePending  = "pending"
	AccountTokenGuardV2ProbeOK       = "ok"
	accountTokenGuardV2PolicyBlocked = "upstream request or policy denied (403); automatic re-login blocked"
)

type AccountTokenGuardV2Record struct {
	RefreshFailureCode   string
	LastRefreshFailureAt *time.Time
}

type AccountTokenGuardV2Settings interface {
	GetValue(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
}
