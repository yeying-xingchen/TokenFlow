package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/stretchr/testify/require"
)

type zhipuQuotaMockUpstream struct {
	lastReq *http.Request
	status  int
	body    string
}

func (u *zhipuQuotaMockUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.lastReq = req.Clone(req.Context())
	status := u.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(u.body)),
	}, nil
}

func (u *zhipuQuotaMockUpstream) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxyURL, accountID, accountConcurrency)
}

type zhipuQuotaMockRepo struct {
	AccountRepository
	account *Account
	updates map[string]any
}

func (r *zhipuQuotaMockRepo) GetByID(_ context.Context, _ int64) (*Account, error) {
	return r.account, nil
}

func (r *zhipuQuotaMockRepo) UpdateExtra(_ context.Context, _ int64, updates map[string]any) error {
	r.updates = updates
	return nil
}

func TestNormalizeZhipuTeamIDs(t *testing.T) {
	t.Parallel()

	require.Equal(t, "", normalizeZhipuOrganizationID(""))
	require.Equal(t, "", normalizeZhipuOrganizationID("   "))
	require.Equal(t, "", normalizeZhipuOrganizationID("org-"))
	require.Equal(t, "org-d37345584F5D4c939457b9780278a7Ca", normalizeZhipuOrganizationID("d37345584F5D4c939457b9780278a7Ca"))
	require.Equal(t, "org-d37345584F5D4c939457b9780278a7Ca", normalizeZhipuOrganizationID("  org-d37345584F5D4c939457b9780278a7Ca  "))
	require.Equal(t, "org-AbC123", normalizeZhipuOrganizationID("ORG-AbC123"))

	require.Equal(t, "", normalizeZhipuProjectID(""))
	require.Equal(t, "", normalizeZhipuProjectID("proj_"))
	require.Equal(t, "proj_0C793C3718Ba420D812B0882aE03Ce02", normalizeZhipuProjectID("0C793C3718Ba420D812B0882aE03Ce02"))
	require.Equal(t, "proj_0C793C3718Ba420D812B0882aE03Ce02", normalizeZhipuProjectID("proj_0C793C3718Ba420D812B0882aE03Ce02"))
	require.Equal(t, "proj_XyZ789", normalizeZhipuProjectID("PROJ_XyZ789"))
}
