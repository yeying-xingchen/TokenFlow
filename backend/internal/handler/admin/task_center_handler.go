package admin

import (
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// TaskCenterHandler serves the read-only admin task center.
type TaskCenterHandler struct {
	service *service.TaskCenterService
}

// NewTaskCenterHandler creates a TaskCenterHandler.
func NewTaskCenterHandler(taskCenterService *service.TaskCenterService) *TaskCenterHandler {
	return &TaskCenterHandler{service: taskCenterService}
}

// List GET /admin/tasks
func (h *TaskCenterHandler) List(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	types, ok := service.NormalizeTaskCenterTypes(strings.Split(c.Query("type"), ","))
	if !ok {
		response.BadRequest(c, "unknown task type")
		return
	}
	items, total, err := h.service.List(c.Request.Context(), service.TaskCenterFilter{
		Types:    types,
		Status:   c.Query("status"),
		Query:    c.Query("q"),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

// Detail GET /admin/tasks/:type/:id
func (h *TaskCenterHandler) Detail(c *gin.Context) {
	taskType := strings.TrimSpace(c.Param("type"))
	taskID := strings.TrimSpace(c.Param("id"))
	if !service.IsTaskCenterType(taskType) {
		response.BadRequest(c, "unknown task type")
		return
	}
	if taskID == "" {
		response.BadRequest(c, "invalid task id")
		return
	}
	detail, err := h.service.Detail(c.Request.Context(), taskType, taskID)
	if err != nil {
		response.NotFound(c, "task not found")
		return
	}
	c.JSON(http.StatusOK, detail)
}
