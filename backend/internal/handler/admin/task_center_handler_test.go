package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type taskCenterRepoStub struct {
	items  []service.TaskCenterTask
	total  int64
	detail *service.TaskCenterDetail
	err    error
	filter service.TaskCenterFilter
}

func (s *taskCenterRepoStub) ListTasks(_ context.Context, filter service.TaskCenterFilter) ([]service.TaskCenterTask, int64, error) {
	s.filter = filter
	return s.items, s.total, s.err
}

func (s *taskCenterRepoStub) GetTask(_ context.Context, _, _ string) (*service.TaskCenterTask, error) {
	if s.detail == nil {
		return nil, sql.ErrNoRows
	}
	return s.detail.Task, nil
}

func (s *taskCenterRepoStub) ListLogs(_ context.Context, _ *service.TaskCenterTask) ([]service.TaskCenterLog, error) {
	if s.detail == nil {
		return nil, s.err
	}
	return s.detail.Logs, s.err
}

func setupTaskCenterRouter(svc *service.TaskCenterService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := NewTaskCenterHandler(svc)
	group := router.Group("/api/v1/admin")
	group.GET("/tasks", handler.List)
	group.GET("/tasks/:type/:id", handler.Detail)
	return router
}

func TestTaskCenterHandlerListSuccess(t *testing.T) {
	repo := &taskCenterRepoStub{
		items: []service.TaskCenterTask{{
			Type:      service.TaskCenterTypeBatchImage,
			ID:        "batch-1",
			Title:     "batch-1",
			Status:    "failed",
			CreatedAt: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC),
		}},
		total: 3,
	}
	router := setupTaskCenterRouter(service.NewTaskCenterService(repo))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/tasks?type=batch_image,usage_cleanup&status=failed&q=batch&page=2&page_size=10", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, []string{service.TaskCenterTypeBatchImage, service.TaskCenterTypeUsageCleanup}, repo.filter.Types)
	require.Equal(t, "failed", repo.filter.Status)
	require.Equal(t, "batch", repo.filter.Query)
	require.Equal(t, 2, repo.filter.Page)
	require.Equal(t, 10, repo.filter.PageSize)

	var resp response.Response
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &resp))
	require.Equal(t, 0, resp.Code)
	data := resp.Data.(map[string]any)
	require.Equal(t, float64(3), data["total"])
	require.Equal(t, float64(2), data["page"])
	require.Len(t, data["items"], 1)
}

func TestTaskCenterHandlerListRejectsUnknownType(t *testing.T) {
	router := setupTaskCenterRouter(service.NewTaskCenterService(&taskCenterRepoStub{}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/tasks?type=does_not_exist", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestTaskCenterHandlerDetailSuccess(t *testing.T) {
	repo := &taskCenterRepoStub{
		detail: &service.TaskCenterDetail{
			Task: &service.TaskCenterTask{
				Type:      service.TaskCenterTypeOpenAIReauth,
				ID:        "42",
				Status:    "failed",
				CreatedAt: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC),
			},
			Logs: []service.TaskCenterLog{{Level: "error", Message: "error: boom"}},
		},
	}
	router := setupTaskCenterRouter(service.NewTaskCenterService(repo))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/tasks/openai_reauth/42", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	require.Equal(t, http.StatusOK, recorder.Code)
	var detail service.TaskCenterDetail
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &detail))
	require.Equal(t, service.TaskCenterTypeOpenAIReauth, detail.Task.Type)
	require.Len(t, detail.Logs, 1)
}

func TestTaskCenterHandlerDetailRejectsUnknownType(t *testing.T) {
	router := setupTaskCenterRouter(service.NewTaskCenterService(&taskCenterRepoStub{}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/tasks/nope/42", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}
