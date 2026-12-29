package handler

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/usecase"
)

// TaskHandler は課題 CRUD および Google Classroom 並列同期エンドポイントを担当する．
type TaskHandler struct {
	taskUC *usecase.TaskUsecase
	syncUC *usecase.SyncUsecase
}

func NewTaskHandler(e *echo.Echo, taskUC *usecase.TaskUsecase, syncUC *usecase.SyncUsecase, authMW echo.MiddlewareFunc) {
	h := &TaskHandler{
		taskUC: taskUC,
		syncUC: syncUC,
	}

	e.GET("/api/groups/:groupId/tasks", h.ListTasks, authMW)
	e.POST("/api/groups/:groupId/tasks", h.CreateManualTask, authMW)
	e.POST("/api/groups/:groupId/tasks/sync", h.SyncGroupTasks, authMW)
	e.PUT("/api/tasks/:taskId", h.UpdateTask, authMW)
	e.PATCH("/api/tasks/:taskId/progress/toggle", h.ToggleProgress, authMW)
	e.DELETE("/api/tasks/:taskId", h.DeleteTask, authMW)
}

func (h *TaskHandler) ListTasks(c echo.Context) error {
	var from, to *time.Time
	if raw := c.QueryParam("from"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return domain.NewBadRequest("from は RFC3339 形式で指定してください")
		}
		from = &t
	}
	if raw := c.QueryParam("to"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return domain.NewBadRequest("to は RFC3339 形式で指定してください")
		}
		to = &t
	}

	tasks, err := h.taskUC.ListTasks(c.Request().Context(), c.Param("groupId"), GetUserID(c), from, to)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ToTaskResponses(tasks))
}

func (h *TaskHandler) CreateManualTask(c echo.Context) error {
	var req struct {
		Title       string     `json:"title"`
		Subject     string     `json:"subject"`
		Description string     `json:"description"`
		LinkURL     string     `json:"link_url"`
		Deadline    *time.Time `json:"deadline"`
		AssigneeIDs []string   `json:"assignee_ids"`
	}
	if err := c.Bind(&req); err != nil {
		return domain.NewBadRequest("リクエスト形式が不正です")
	}

	task, err := h.taskUC.CreateManualTask(c.Request().Context(), c.Param("groupId"), GetUserID(c), usecase.CreateTaskInput{
		Title:       req.Title,
		Subject:     req.Subject,
		Description: req.Description,
		LinkURL:     req.LinkURL,
		Deadline:    req.Deadline,
		AssigneeIDs: req.AssigneeIDs,
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, ToTaskResponse(task))
}

func (h *TaskHandler) SyncGroupTasks(c echo.Context) error {
	result, err := h.syncUC.SyncGroup(c.Request().Context(), c.Param("groupId"), GetUserID(c))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{
		"synced_task_count": result.SyncedTaskCount,
		"synced_members":    result.SyncedMembers,
		"failed_members":    result.FailedMembers,
		"tasks":             ToTaskResponses(result.Tasks),
	})
}

func (h *TaskHandler) UpdateTask(c echo.Context) error {
	var req struct {
		Title       string     `json:"title"`
		Subject     string     `json:"subject"`
		Description string     `json:"description"`
		LinkURL     string     `json:"link_url"`
		Deadline    *time.Time `json:"deadline"`
		AssigneeIDs []string   `json:"assignee_ids"`
	}
	if err := c.Bind(&req); err != nil {
		return domain.NewBadRequest("リクエスト形式が不正です")
	}

	updated, err := h.taskUC.UpdateTask(c.Request().Context(), c.Param("taskId"), GetUserID(c), usecase.UpdateTaskInput{
		Title:       req.Title,
		Subject:     req.Subject,
		Description: req.Description,
		LinkURL:     req.LinkURL,
		Deadline:    req.Deadline,
		AssigneeIDs: req.AssigneeIDs,
	})
	if err != nil {
		return err
	}
	if updated == nil {
		return c.JSON(http.StatusOK, map[string]any{
			"deleted": true,
			"message": "担当者が 0 人になったため課題を自動削除しました",
		})
	}
	return c.JSON(http.StatusOK, ToTaskResponse(updated))
}

func (h *TaskHandler) ToggleProgress(c echo.Context) error {
	isCompleted, err := h.taskUC.ToggleProgress(c.Request().Context(), c.Param("taskId"), GetUserID(c))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{
		"is_completed": isCompleted,
	})
}

func (h *TaskHandler) DeleteTask(c echo.Context) error {
	if err := h.taskUC.DeleteTask(c.Request().Context(), c.Param("taskId"), GetUserID(c)); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
