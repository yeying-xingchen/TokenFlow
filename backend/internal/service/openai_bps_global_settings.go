package service

import (
	"context"
	"errors"
)

// openAISIWCOAuthRepositoryAdapter joins the SIWC credential store with the
// common re-auth task store. The common worker already understands the SIWC
// profile, but the two stores intentionally have different interfaces.
type openAISIWCOAuthRepositoryAdapter struct {
	credentials OpenAISIWCRepository
	tasks       OpenAIOAuthReauthRepository
}

var _ OpenAISIWCOAuthRepository = (*openAISIWCOAuthRepositoryAdapter)(nil)

func (r *openAISIWCOAuthRepositoryAdapter) SIWCRegistration(ctx context.Context, accountID int64, host string) (string, string, error) {
	return r.credentials.SIWCRegistration(ctx, accountID, host)
}

func (r *openAISIWCOAuthRepositoryAdapter) GetSIWCCredentials(ctx context.Context, accountID int64) (string, error) {
	return r.credentials.GetSIWCCredentials(ctx, accountID)
}

func (r *openAISIWCOAuthRepositoryAdapter) CreateSIWCTask(ctx context.Context, accountID int64, expectedHash string) (*OpenAIOAuthReauthTaskRecord, error) {
	creator, ok := r.tasks.(interface {
		CreateSIWCTask(context.Context, int64, string) (*OpenAIOAuthReauthTaskRecord, error)
	})
	if !ok {
		return nil, errors.New("SIWC task storage is unavailable")
	}
	return creator.CreateSIWCTask(ctx, accountID, expectedHash)
}

func (r *openAISIWCOAuthRepositoryAdapter) SaveSIWCCredentials(ctx context.Context, accountID int64, credentials map[string]any, expected, replacement string, exactCredentials bool, task *OpenAIOAuthReauthTaskRecord) (bool, error) {
	changed, err := r.credentials.SaveSIWCCredentials(ctx, accountID, credentials, expected, replacement, exactCredentials)
	if err != nil || !changed || task == nil {
		return changed, err
	}
	if err := r.tasks.MarkSucceeded(ctx, task.ID, task.WorkerID); err != nil {
		return false, err
	}
	return true, nil
}

func (s *SettingService) GetProtocolFeatureEnabled(ctx context.Context, key string) (bool, error) {
	if s == nil || s.settingRepo == nil {
		return true, nil
	}
	value, err := s.settingRepo.GetValue(ctx, key)
	if errors.Is(err, ErrSettingNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return value != "false", nil
}

func (s *OpenAIGatewayService) excelBPSGloballyEnabled(ctx context.Context) bool {
	if s == nil || s.settingService == nil {
		return true
	}
	enabled, err := s.settingService.GetProtocolFeatureEnabled(ctx, SettingKeyExcelBPSEnabled)
	return err == nil && enabled
}

func (s *OpenAIOAuthReauthService) siwcRepository() (OpenAISIWCOAuthRepository, error) {
	if err := s.ensureReady(); err != nil {
		return nil, err
	}
	if err := s.ensureDurableEncryption(); err != nil {
		return nil, err
	}
	if s.siwcCredentials != nil {
		return &openAISIWCOAuthRepositoryAdapter{credentials: s.siwcCredentials, tasks: s.repo}, nil
	}
	repo, ok := s.repo.(OpenAISIWCOAuthRepository)
	if !ok {
		return nil, errors.New("SIWC credential storage is unavailable")
	}
	return repo, nil
}
