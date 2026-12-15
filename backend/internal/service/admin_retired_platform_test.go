//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type retiredAdminAccountRepo struct {
	accountRepoStub
	account *Account
}

func (r *retiredAdminAccountRepo) GetByID(context.Context, int64) (*Account, error) {
	return r.account, nil
}

func (r *retiredAdminAccountRepo) GetByIDs(context.Context, []int64) ([]*Account, error) {
	return []*Account{r.account}, nil
}

func TestAdminService_RetiredPlatformsReadDeleteOnly(t *testing.T) {
	ctx := context.Background()
	for _, platform := range []string{PlatformKimi, PlatformZhipu, PlatformDeepseek, PlatformMiniMax} {
		t.Run(platform, func(t *testing.T) {
			repo := &retiredAdminAccountRepo{account: codingAccount(platform)}
			groups := newDuplicateGroupRepoStub(&Group{ID: 1, Platform: platform})
			svc := &adminServiceImpl{accountRepo: repo, groupRepo: groups}
			_, err := svc.CreateAccount(ctx, &CreateAccountInput{Platform: platform})
			require.ErrorIs(t, err, errRetiredPlatform)
			_, err = svc.DuplicateAccount(ctx, 1, "", "")
			require.ErrorIs(t, err, errRetiredPlatform)
			_, err = svc.UpdateAccount(ctx, 1, &UpdateAccountInput{Status: StatusActive})
			require.ErrorIs(t, err, errRetiredPlatform)
			_, err = svc.SetAccountSchedulable(ctx, 1, true)
			require.ErrorIs(t, err, errRetiredPlatform)
			_, err = svc.BulkUpdateAccounts(ctx, &BulkUpdateAccountsInput{AccountIDs: []int64{1}, Status: StatusActive})
			require.ErrorIs(t, err, errRetiredPlatform)
			_, err = svc.CreateGroup(ctx, &CreateGroupInput{Platform: platform})
			require.ErrorIs(t, err, errRetiredPlatform)
			_, err = svc.UpdateGroup(ctx, 1, &UpdateGroupInput{Status: StatusActive})
			require.ErrorIs(t, err, errRetiredPlatform)
			_, err = svc.DuplicateGroup(ctx, 1, "", "")
			require.ErrorIs(t, err, errRetiredPlatform)
			account, err := svc.GetAccount(ctx, 1)
			require.NoError(t, err)
			require.Equal(t, platform, account.Platform)
			require.NoError(t, svc.DeleteAccount(ctx, 1))
			require.Equal(t, []int64{1}, repo.deletedIDs)
		})
	}
}

func TestAdminService_RejectsRetiredCompositeModelTargets(t *testing.T) {
	for _, route := range []CompositeRouteInput{
		{PublicModel: "deepseek-chat", TargetPlatform: PlatformOpenAI},
		{PublicModel: "alias", TargetPlatform: PlatformOpenCodeGo, UpstreamModel: "z-ai/glm-5"},
	} {
		_, err := compositeRouteFromInput(42, route)
		require.ErrorIs(t, err, errRetiredModel)
	}
}

func TestAdminService_RejectsRetiredMappingsOnActivePlatforms(t *testing.T) {
	ctx := context.Background()
	svc := &adminServiceImpl{accountRepo: &retiredAdminAccountRepo{account: paygAccount(PlatformOpenAI)}}
	for _, credentials := range []map[string]any{
		{"model_mapping": map[string]any{"retired-alias": "openrouter/moonshotai/kimi-k2"}},
		{"model_mapping": map[string]string{"qwen*": "gpt-5"}},
		{"compact_model_mapping": map[string]any{"*": "glm-5"}},
	} {
		_, err := svc.CreateAccount(ctx, &CreateAccountInput{Platform: PlatformOpenAI, Credentials: credentials})
		require.ErrorIs(t, err, errRetiredModel)
		_, err = svc.UpdateAccount(ctx, 1, &UpdateAccountInput{Credentials: credentials})
		require.ErrorIs(t, err, errRetiredModel)
		_, err = svc.BulkUpdateAccounts(ctx, &BulkUpdateAccountsInput{AccountIDs: []int64{1}, Credentials: credentials})
		require.ErrorIs(t, err, errRetiredModel)
	}
	_, err := svc.CreateAccount(ctx, &CreateAccountInput{Platform: PlatformOllamaCloud, Extra: map[string]any{OllamaCloudAllowedModelsExtraKey: []any{"gpt-oss:120b", "qwen3:32b"}}})
	require.ErrorIs(t, err, errRetiredModel)
	_, err = svc.CreateGroup(ctx, &CreateGroupInput{Platform: PlatformOpenAI, DefaultMappedModel: "minimax-m3"})
	require.ErrorIs(t, err, errRetiredModel)
	_, err = svc.UpdateGroup(ctx, 1, &UpdateGroupInput{MessagesDispatchModelConfig: &OpenAIMessagesDispatchModelConfig{ExactModelMappings: map[string]string{"alias": "deepseek-chat"}}})
	require.ErrorIs(t, err, errRetiredModel)
}
