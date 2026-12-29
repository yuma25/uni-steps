package domain

import "time"

const (
	SourceManual          = "manual"
	SourceGoogleClassroom = "google_classroom"
)

// Task はカレンダーに表示する課題エンティティである．
type Task struct {
	ID               string
	GroupID          string
	Source           string
	ExternalID       string
	CreatorID        *string
	Title            string
	Subject          string
	Description      string
	LinkURL          string
	Deadline         *time.Time
	IsLMSDeadlineSet bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Progresses       []*TaskProgress
}

// TaskProgress は課題に対する各メンバーの完了状況を表す．
type TaskProgress struct {
	TaskID      string
	UserID      string
	UserName    string
	AvatarURL   string
	IsCompleted bool
	UpdatedAt   time.Time
}

// SyncedTaskInput は Google Classroom から取得した 1 課題＋対象メンバーの進捗データである．
type SyncedTaskInput struct {
	ExternalID       string
	Title            string
	Subject          string
	Description      string
	LinkURL          string
	Deadline         *time.Time
	IsLMSDeadlineSet bool
	Progresses       []*TaskProgress
}
