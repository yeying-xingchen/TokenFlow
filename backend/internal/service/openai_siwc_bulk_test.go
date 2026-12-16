//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
)

func newSIWCBulkAdminTest(t *testing.T) (*adminServiceImpl, *accountRepoStubForBulkUpdate, *siwcTestRepo, *Account) {
	t.Helper()
	siwc, oauth, grantRepo, _, account := newSIWCTestService()
	t.Cleanup(oauth.sessionStore.Stop)
	repo := &accountRepoStubForBulkUpdate{getByIDsAccounts: []*Account{account}}
	admin := &adminServiceImpl{accountRepo: repo, siwcService: siwc}
	return admin, repo, grantRepo, account
}

func saveSIWCBulkTestGrant(t *testing.T, repo *siwcTestRepo) {
	t.Helper()
	grant := siwcGrant{AccessToken: "access", RefreshToken: "refresh", ClientID: "issued", Subject: "subscriber", Email: "user@example.com", Workspace: "acct-1", Scope: openai.SIWCDirectScope, ExpiresAt: time.Now().Add(time.Hour).Unix()}
	raw, err := json.Marshal(grant)
	require.NoError(t, err)
	repo.ciphertext = "ENC:" + string(raw)
}

func TestAdminBulkUpdateSIWCEnableRequiresBoundGrant(t *testing.T) {
	admin, repo, grantRepo, _ := newSIWCBulkAdminTest(t)
	saveSIWCBulkTestGrant(t, grantRepo)
	result, err := admin.BulkUpdateAccounts(context.Background(), &BulkUpdateAccountsInput{AccountIDs: []int64{42}, Extra: map[string]any{OpenAISIWCEnabledKey: true}})
	require.NoError(t, err)
	require.Equal(t, 1, result.Success)
	require.Equal(t, true, repo.lastBulkUpdate.Extra[OpenAISIWCEnabledKey])
}

func TestAdminBulkUpdateSIWCDisableDoesNotRequireGrant(t *testing.T) {
	admin, repo, _, _ := newSIWCBulkAdminTest(t)
	result, err := admin.BulkUpdateAccounts(context.Background(), &BulkUpdateAccountsInput{AccountIDs: []int64{42}, Extra: map[string]any{OpenAISIWCEnabledKey: false}})
	require.NoError(t, err)
	require.Equal(t, 1, result.Success)
	require.Equal(t, false, repo.lastBulkUpdate.Extra[OpenAISIWCEnabledKey])
}

func TestAdminBulkUpdateSIWCEnableRejectsUnboundAccountBeforeWrite(t *testing.T) {
	admin, repo, _, _ := newSIWCBulkAdminTest(t)
	result, err := admin.BulkUpdateAccounts(context.Background(), &BulkUpdateAccountsInput{AccountIDs: []int64{42}, Extra: map[string]any{OpenAISIWCEnabledKey: true}})
	require.Error(t, err)
	require.Nil(t, result)
	require.Zero(t, repo.bulkUpdateCalls)
}

func TestAdminBulkUpdateSIWCRejectsIneligibleAccount(t *testing.T) {
	admin, repo, grantRepo, account := newSIWCBulkAdminTest(t)
	account.Type = AccountTypeAPIKey
	saveSIWCBulkTestGrant(t, grantRepo)
	result, err := admin.BulkUpdateAccounts(context.Background(), &BulkUpdateAccountsInput{AccountIDs: []int64{42}, Extra: map[string]any{OpenAISIWCEnabledKey: true}})
	require.Error(t, err)
	require.Nil(t, result)
	require.Zero(t, repo.bulkUpdateCalls)
}

func TestAdminBulkUpdateSIWCRejectsNonBooleanSetting(t *testing.T) {
	admin, repo, _, _ := newSIWCBulkAdminTest(t)
	result, err := admin.BulkUpdateAccounts(context.Background(), &BulkUpdateAccountsInput{AccountIDs: []int64{42}, Extra: map[string]any{OpenAISIWCEnabledKey: "true"}})
	require.Error(t, err)
	require.Nil(t, result)
	require.Zero(t, repo.bulkUpdateCalls)
}
