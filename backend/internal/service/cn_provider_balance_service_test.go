//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type cnBalanceProbeRepo struct {
	AccountRepository
	account     *Account
	extraWrites []map[string]any
}

func (r *cnBalanceProbeRepo) GetByID(_ context.Context, _ int64) (*Account, error) {
	return r.account, nil
}

func (r *cnBalanceProbeRepo) UpdateExtra(_ context.Context, _ int64, updates map[string]any) error {
	r.extraWrites = append(r.extraWrites, updates)
	return nil
}

func TestCNProviderBalanceService_ClineDistinguishesMissingAndZeroBalances(t *testing.T) {
	for _, tc := range []struct {
		body    string
		success bool
	}{
		{`{}`, false},
		{`{"balance":{}}`, false},
		{`{"balance":0}`, true},
	} {
		t.Run(tc.body, func(t *testing.T) {
			repo := &cnBalanceProbeRepo{account: clineTestAccount(42)}
			upstream := newClineAccountUpstream(commandCodeAlphaResponse{}, tc.body)
			svc := NewCNProviderBalanceService(repo, nil, upstream, nil)
			result, err := svc.QueryBalance(context.Background(), repo.account.ID)
			require.NoError(t, err)
			require.Equal(t, tc.success, result.Success)
			require.Equal(t, tc.success, result.Persisted)
			if tc.success {
				require.Len(t, repo.extraWrites, 1)
				require.Zero(t, repo.extraWrites[0]["cline_balance"])
			} else {
				require.Empty(t, repo.extraWrites)
			}
		})
	}
}
