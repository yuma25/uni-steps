package handler

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/usecase"
)

// GroupHandler はグループ管理エンドポイントを担当する．
type GroupHandler struct {
	groupUC *usecase.GroupUsecase
}

func NewGroupHandler(e *echo.Echo, groupUC *usecase.GroupUsecase, authMW echo.MiddlewareFunc) {
	h := &GroupHandler{groupUC: groupUC}

	g := e.Group("/api/groups", authMW)
	g.GET("", h.ListMyGroups)
	g.POST("", h.CreateGroup)
	g.POST("/join", h.JoinGroup)
	g.GET("/:groupId", h.GetGroup)
	g.PATCH("/:groupId/settings", h.UpdateSettings)
	g.PUT("/:groupId/owner", h.TransferOwnership)
	g.DELETE("/:groupId/members/me", h.LeaveGroup)
	g.DELETE("/:groupId", h.DeleteGroup)
	g.GET("/:groupId/notifications", h.GetNotificationLogs)
}

func (h *GroupHandler) ListMyGroups(c echo.Context) error {
	userID := GetUserID(c)
	groups, err := h.groupUC.ListUserGroups(c.Request().Context(), userID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ToGroupResponses(groups, userID))
}

func (h *GroupHandler) CreateGroup(c echo.Context) error {
	var req struct {
		Name string `json:"name"`
	}
	if err := c.Bind(&req); err != nil {
		return domain.NewBadRequest("リクエスト形式が不正です")
	}

	userID := GetUserID(c)
	group, err := h.groupUC.CreateGroup(c.Request().Context(), userID, req.Name)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, ToGroupResponse(group, userID))
}

func (h *GroupHandler) JoinGroup(c echo.Context) error {
	var req struct {
		InviteCode string `json:"invite_code"`
	}
	if err := c.Bind(&req); err != nil {
		return domain.NewBadRequest("リクエスト形式が不正です")
	}

	userID := GetUserID(c)
	group, err := h.groupUC.JoinByInviteCode(c.Request().Context(), userID, req.InviteCode)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ToGroupResponse(group, userID))
}

func (h *GroupHandler) GetGroup(c echo.Context) error {
	userID := GetUserID(c)
	group, err := h.groupUC.GetGroup(c.Request().Context(), c.Param("groupId"), userID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ToGroupResponse(group, userID))
}

func (h *GroupHandler) UpdateSettings(c echo.Context) error {
	var req struct {
		Name                    string  `json:"name"`
		RemindIntervals         []int   `json:"remind_intervals"`
		AICharacter             string  `json:"ai_character"`
		LineChannelToken        string  `json:"line_channel_token"`
		LineGroupID             string  `json:"line_group_id"`
		SharedDriveURL          *string `json:"shared_drive_url"`
		TestNotificationMessage *string `json:"test_notification_message"`
		SummaryMorningTime      string  `json:"summary_morning_time"`
		SummaryEveningTime      string  `json:"summary_evening_time"`
	}
	if err := c.Bind(&req); err != nil {
		return domain.NewBadRequest("リクエスト形式が不正です")
	}

	userID := GetUserID(c)
	updated, err := h.groupUC.UpdateSettings(c.Request().Context(), c.Param("groupId"), userID, usecase.GroupSettingsInput{
		Name:                    req.Name,
		RemindIntervals:         req.RemindIntervals,
		AICharacter:             req.AICharacter,
		LineChannelToken:        req.LineChannelToken,
		LineGroupID:             req.LineGroupID,
		SharedDriveURL:          req.SharedDriveURL,
		TestNotificationMessage: req.TestNotificationMessage,
		SummaryMorningTime:      req.SummaryMorningTime,
		SummaryEveningTime:      req.SummaryEveningTime,
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ToGroupResponse(updated, userID))
}

func (h *GroupHandler) TransferOwnership(c echo.Context) error {
	var req struct {
		NewOwnerID string `json:"new_owner_id"`
	}
	if err := c.Bind(&req); err != nil || req.NewOwnerID == "" {
		return domain.NewBadRequest("new_owner_id は必須です")
	}

	if err := h.groupUC.TransferOwnership(c.Request().Context(), c.Param("groupId"), GetUserID(c), req.NewOwnerID); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "オーナー権限を譲渡しました"})
}

func (h *GroupHandler) LeaveGroup(c echo.Context) error {
	if err := h.groupUC.LeaveGroup(c.Request().Context(), c.Param("groupId"), GetUserID(c)); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *GroupHandler) DeleteGroup(c echo.Context) error {
	if err := h.groupUC.DeleteGroup(c.Request().Context(), c.Param("groupId"), GetUserID(c)); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *GroupHandler) GetNotificationLogs(c echo.Context) error {
	limit := 50
	if raw := c.QueryParam("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			limit = v
		}
	}

	logs, err := h.groupUC.GetNotificationLogs(c.Request().Context(), c.Param("groupId"), GetUserID(c), limit)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ToNotificationLogResponses(logs))
}
