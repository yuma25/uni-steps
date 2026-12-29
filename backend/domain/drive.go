package domain

import "time"

const DriveFolderMimeType = "application/vnd.google-apps.folder"

// DriveItem は Google Drive 上のファイルまたはフォルダを表すエンティティである．
type DriveItem struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	MimeType     string     `json:"mime_type"`
	IsFolder     bool       `json:"is_folder"`
	Size         int64      `json:"size"`
	WebViewLink  string     `json:"web_view_link"`
	ModifiedTime *time.Time `json:"modified_time"`
}
