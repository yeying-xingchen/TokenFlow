package service

import (
	"encoding/json"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type openAITOTPBinding struct {
	Version             int    `json:"v"`
	Secret              string `json:"secret"`
	FactorID            string `json:"factor_id,omitempty"`
	EnrollmentSessionID string `json:"enrollment_session_id,omitempty"`
	RecoveryTaskID      int64  `json:"recovery_task_id,omitempty"`
}

func validTOTPFactorID(id string) bool {
	if len(id) < 1 || len(id) > 256 {
		return false
	}
	for _, c := range id {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

func (s *OpenAIOAuthReauthService) decryptTOTP(ciphertext string) (openAITOTPBinding, error) {
	raw, err := s.decryptReauthSecret(ciphertext, "TOTP recovery record cannot be decrypted")
	if err != nil {
		return openAITOTPBinding{}, err
	}
	b := openAITOTPBinding{Secret: raw}
	if strings.HasPrefix(strings.TrimSpace(raw), "{") {
		if json.Unmarshal([]byte(raw), &b) != nil || b.Version != 1 || b.Secret == "" || (b.FactorID != "" && !validTOTPFactorID(b.FactorID)) {
			return openAITOTPBinding{}, infraerrors.BadRequest("TOTP_BINDING_INVALID", "Invalid saved TOTP binding")
		}
	}
	return b, nil
}
