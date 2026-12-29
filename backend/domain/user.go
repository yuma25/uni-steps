package domain

import "time"

// User は Google OAuth でログインしたユーザーを表すエンティティである．
type User struct {
	ID                 string
	Name               string
	Email              string
	AvatarURL          string
	GoogleAccessToken  string
	GoogleRefreshToken string
	GoogleTokenExpiry  *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// Session は HttpOnly Cookie 認証用のセッションを表すエンティティである．
type Session struct {
	TokenHash string
	UserID    string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// PushSubscription は 1 ユーザーの 1 端末に対応する Web Push 購読情報である．
type PushSubscription struct {
	ID        string
	UserID    string
	Endpoint  string
	P256dh    string
	Auth      string
	UserAgent string
	CreatedAt time.Time
}

// PushPayload は Web Push 通知でブラウザの Service Worker へ送るデータである．
type PushPayload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

// PushSendResult は複数端末への Web Push 送信結果サマリーである．
type PushSendResult struct {
	SentCount    int `json:"sent_count"`
	FailedCount  int `json:"failed_count"`
	RemovedCount int `json:"removed_count"`
}
