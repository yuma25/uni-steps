package handler

import (
	"time"

	"github.com/yuma25/uni-steps/domain"
)

// GroupMemberResponse はグループメンバー情報の DTO である．
type GroupMemberResponse struct {
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	AvatarURL string    `json:"avatar_url"`
	Role      string    `json:"role"`
	JoinedAt  time.Time `json:"joined_at"`
}

// GroupResponse はクライアントへ返却するグループ情報の DTO である．
// セキュリティ保護のため LINE Channel Access Token 本体は返却せず HasLineConfig のみ返す．
type GroupResponse struct {
	ID                      string                 `json:"id"`
	Name                    string                 `json:"name"`
	InviteCode              string                 `json:"invite_code"`
	HasLineToken            bool                   `json:"has_line_token"`
	HasLineConfig           bool                   `json:"has_line_config"`
	LineChannelToken        string                 `json:"line_channel_token,omitempty"`
	LineGroupID             string                 `json:"line_group_id,omitempty"`
	SharedDriveURL          string                 `json:"shared_drive_url"`
	TestNotificationMessage string                 `json:"test_notification_message"`
	RemindIntervals         []int                  `json:"remind_intervals"`
	AICharacter             string                 `json:"ai_character"`
	SummaryMorningTime      string                 `json:"summary_morning_time"`
	SummaryEveningTime      string                 `json:"summary_evening_time"`
	LastSyncedAt            *time.Time             `json:"last_synced_at"`
	CreatedAt               time.Time              `json:"created_at"`
	Members                 []*GroupMemberResponse `json:"members"`
}

func ToGroupResponse(g *domain.Group, viewerUserID string) *GroupResponse {
	if g == nil {
		return nil
	}
	isOwner := false
	members := make([]*GroupMemberResponse, 0, len(g.Members))
	for _, m := range g.Members {
		if m.UserID == viewerUserID && m.Role == domain.RoleOwner {
			isOwner = true
		}
		members = append(members, &GroupMemberResponse{
			UserID:    m.UserID,
			Name:      m.Name,
			Email:     m.Email,
			AvatarURL: m.AvatarURL,
			Role:      m.Role,
			JoinedAt:  m.JoinedAt,
		})
	}
	resp := &GroupResponse{
		ID:                      g.ID,
		Name:                    g.Name,
		InviteCode:              g.InviteCode,
		HasLineToken:            g.LineChannelToken != "",
		HasLineConfig:           g.LineChannelToken != "" && g.LineGroupID != "",
		LineGroupID:             g.LineGroupID,
		SharedDriveURL:          g.SharedDriveURL,
		TestNotificationMessage: g.TestNotificationMessage,
		RemindIntervals:         g.RemindIntervals,
		AICharacter:             g.AICharacter,
		SummaryMorningTime:      g.SummaryMorningTime,
		SummaryEveningTime:      g.SummaryEveningTime,
		LastSyncedAt:            g.LastSyncedAt,
		CreatedAt:               g.CreatedAt,
		Members:                 members,
	}
	if isOwner {
		resp.LineChannelToken = g.LineChannelToken
	}
	return resp
}

func ToGroupResponses(groups []*domain.Group, viewerUserID string) []*GroupResponse {
	res := make([]*GroupResponse, 0, len(groups))
	for _, g := range groups {
		res = append(res, ToGroupResponse(g, viewerUserID))
	}
	return res
}

// TaskProgressResponse は課題のメンバー別進捗 DTO である．
type TaskProgressResponse struct {
	UserID      string    `json:"user_id"`
	UserName    string    `json:"user_name"`
	AvatarURL   string    `json:"avatar_url"`
	IsCompleted bool      `json:"is_completed"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// TaskResponse は課題情報の DTO である．
type TaskResponse struct {
	ID               string                  `json:"id"`
	GroupID          string                  `json:"group_id"`
	Source           string                  `json:"source"`
	ExternalID       string                  `json:"external_id,omitempty"`
	CreatorID        *string                 `json:"creator_id"`
	Title            string                  `json:"title"`
	Subject          string                  `json:"subject"`
	Description      string                  `json:"description"`
	LinkURL          string                  `json:"link_url"`
	Deadline         *time.Time              `json:"deadline"`
	IsLMSDeadlineSet bool                    `json:"is_lms_deadline_set"`
	CreatedAt        time.Time               `json:"created_at"`
	UpdatedAt        time.Time               `json:"updated_at"`
	Progresses       []*TaskProgressResponse `json:"progresses"`
}

func ToTaskResponse(t *domain.Task) *TaskResponse {
	if t == nil {
		return nil
	}
	progs := make([]*TaskProgressResponse, 0, len(t.Progresses))
	for _, p := range t.Progresses {
		progs = append(progs, &TaskProgressResponse{
			UserID:      p.UserID,
			UserName:    p.UserName,
			AvatarURL:   p.AvatarURL,
			IsCompleted: p.IsCompleted,
			UpdatedAt:   p.UpdatedAt,
		})
	}
	return &TaskResponse{
		ID:               t.ID,
		GroupID:          t.GroupID,
		Source:           t.Source,
		ExternalID:       t.ExternalID,
		CreatorID:        t.CreatorID,
		Title:            t.Title,
		Subject:          t.Subject,
		Description:      t.Description,
		LinkURL:          t.LinkURL,
		Deadline:         t.Deadline,
		IsLMSDeadlineSet: t.IsLMSDeadlineSet,
		CreatedAt:        t.CreatedAt,
		UpdatedAt:        t.UpdatedAt,
		Progresses:       progs,
	}
}

func ToTaskResponses(tasks []*domain.Task) []*TaskResponse {
	res := make([]*TaskResponse, 0, len(tasks))
	for _, t := range tasks {
		res = append(res, ToTaskResponse(t))
	}
	return res
}

// NotificationLogResponse は通知履歴 DTO である．
type NotificationLogResponse struct {
	ID        string    `json:"id"`
	GroupID   string    `json:"group_id"`
	UserID    *string   `json:"user_id"`
	Type      string    `json:"type"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

func ToNotificationLogResponses(logs []*domain.NotificationLog) []*NotificationLogResponse {
	res := make([]*NotificationLogResponse, 0, len(logs))
	for _, l := range logs {
		res = append(res, &NotificationLogResponse{
			ID:        l.ID,
			GroupID:   l.GroupID,
			UserID:    l.UserID,
			Type:      l.Type,
			Message:   l.Message,
			CreatedAt: l.CreatedAt,
		})
	}
	return res
}
