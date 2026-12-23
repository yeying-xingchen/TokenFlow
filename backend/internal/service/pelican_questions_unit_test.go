//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPelicanQuestionFreezeUsesOneIdentityPerRound(t *testing.T) {
	bank := builtinPelicanQuestionBank()
	plan := &PelicanTestConfig{QuestionKind: "pelican", PromptMode: PelicanPromptModeRandom, ParallelCount: 3}
	round := bank.freeze(plan, "scheduled:round", nil)
	require.NotNil(t, round.PelicanQuestion)
	require.Equal(t, "scheduled:round", round.PelicanQuestion.RoundID)
	require.Equal(t, intelligenceTestPrompt(round), round.ActualPrompt)
	require.Contains(t, round.ActualPrompt, PelicanDeliveryContract)
	require.Empty(t, plan.Prompt)
	require.Nil(t, plan.PelicanQuestion)
	require.Equal(t, round.PelicanQuestion.ID, bank.freeze(plan, "scheduled:round", nil).PelicanQuestion.ID)
}

func TestPelicanQuestionCustomPromptDoesNotReadBank(t *testing.T) {
	svc := &AccountTestService{}
	bank, err := svc.pelicanBankForPlan(context.Background(), &PelicanTestConfig{Prompt: "custom"}, time.Now())
	require.NoError(t, err)
	require.Nil(t, bank)
	cfg := builtinPelicanQuestionBank().freeze(&PelicanTestConfig{Prompt: "custom", PromptMode: "custom"}, "round", nil)
	require.Equal(t, "custom", cfg.Prompt)
	require.Nil(t, cfg.PelicanQuestion)
}

func TestPelicanOutputValidation(t *testing.T) {
	require.Empty(t, intelligenceTestOutputError(&PelicanTestConfig{QuestionKind: "pelican"}, "<html></html>"))
	require.Equal(t, pelicanErrEmptyOutput, intelligenceTestOutputError(&PelicanTestConfig{QuestionKind: "pelican"}, " "))
	require.NotEmpty(t, intelligenceTestOutputError(&PelicanTestConfig{QuestionKind: "pelican"}, "not html"))
	require.Empty(t, intelligenceTestOutputError(&PelicanTestConfig{QuestionKind: "candy"}, "21"))
}
