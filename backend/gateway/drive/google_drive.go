package drive

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
	"golang.org/x/oauth2"
	gdrive "google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

// GoogleDriveService は Google Drive API v3 を用いた DriveService の具象実装である．
type GoogleDriveService struct {
	userRepo port.UserRepository
	oauthCfg *oauth2.Config
}

var _ port.DriveService = (*GoogleDriveService)(nil)

func NewGoogleDriveService(ur port.UserRepository, cfg *oauth2.Config) *GoogleDriveService {
	return &GoogleDriveService{
		userRepo: ur,
		oauthCfg: cfg,
	}
}

func (s *GoogleDriveService) newClient(ctx context.Context, userID string) (*gdrive.Service, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("ユーザー情報の取得に失敗しました: %w", err)
	}
	if user == nil || user.GoogleAccessToken == "" {
		return nil, fmt.Errorf("Google 連携トークンが存在しません")
	}

	var expiry time.Time
	if user.GoogleTokenExpiry != nil {
		expiry = *user.GoogleTokenExpiry
	}
	initialToken := &oauth2.Token{
		AccessToken:  user.GoogleAccessToken,
		RefreshToken: user.GoogleRefreshToken,
		Expiry:       expiry,
		TokenType:    "Bearer",
	}

	ts := &cachedTokenSource{
		ctx:             ctx,
		userID:          userID,
		userRepo:        s.userRepo,
		source:          s.oauthCfg.TokenSource(ctx, initialToken),
		lastAccessToken: user.GoogleAccessToken,
	}

	httpClient := oauth2.NewClient(ctx, ts)
	return gdrive.NewService(ctx, option.WithHTTPClient(httpClient))
}

func (s *GoogleDriveService) ListFiles(ctx context.Context, userID, folderID string) ([]*domain.DriveItem, error) {
	srv, err := s.newClient(ctx, userID)
	if err != nil {
		return nil, err
	}

	escapedID := strings.ReplaceAll(folderID, "'", "\\'")
	q := fmt.Sprintf("'%s' in parents and trashed = false", escapedID)

	resp, err := srv.Files.List().
		Q(q).
		OrderBy("folder,name").
		PageSize(100).
		SupportsAllDrives(true).
		IncludeItemsFromAllDrives(true).
		Fields(googleapi.Field("files(id,name,mimeType,size,webViewLink,modifiedTime)")).
		Context(ctx).
		Do()
	if err != nil {
		return nil, err
	}

	items := make([]*domain.DriveItem, 0, len(resp.Files))
	for _, f := range resp.Files {
		items = append(items, toDriveItem(f))
	}
	return items, nil
}

func (s *GoogleDriveService) CreateFolder(ctx context.Context, userID, parentFolderID, name string) (*domain.DriveItem, error) {
	srv, err := s.newClient(ctx, userID)
	if err != nil {
		return nil, err
	}

	created, err := srv.Files.Create(&gdrive.File{
		Name:     name,
		MimeType: domain.DriveFolderMimeType,
		Parents:  []string{parentFolderID},
	}).
		SupportsAllDrives(true).
		Fields(googleapi.Field("id,name,mimeType,size,webViewLink,modifiedTime")).
		Context(ctx).
		Do()
	if err != nil {
		return nil, err
	}
	return toDriveItem(created), nil
}

func (s *GoogleDriveService) UploadFile(ctx context.Context, userID, parentFolderID, fileName, mimeType string, content io.Reader) (*domain.DriveItem, error) {
	srv, err := s.newClient(ctx, userID)
	if err != nil {
		return nil, err
	}

	meta := &gdrive.File{
		Name:    fileName,
		Parents: []string{parentFolderID},
	}

	call := srv.Files.Create(meta).
		SupportsAllDrives(true).
		Fields(googleapi.Field("id,name,mimeType,size,webViewLink,modifiedTime")).
		Context(ctx)

	if mimeType != "" {
		call = call.Media(content, googleapi.ContentType(mimeType))
	} else {
		call = call.Media(content)
	}

	created, err := call.Do()
	if err != nil {
		return nil, err
	}
	return toDriveItem(created), nil
}

func (s *GoogleDriveService) TrashFile(ctx context.Context, userID, fileID string) error {
	srv, err := s.newClient(ctx, userID)
	if err != nil {
		return err
	}

	_, err = srv.Files.Update(fileID, &gdrive.File{Trashed: true}).
		SupportsAllDrives(true).
		Context(ctx).
		Do()
	return err
}

func toDriveItem(f *gdrive.File) *domain.DriveItem {
	var modTime *time.Time
	if f.ModifiedTime != "" {
		if t, err := time.Parse(time.RFC3339, f.ModifiedTime); err == nil {
			modTime = &t
		}
	}
	return &domain.DriveItem{
		ID:           f.Id,
		Name:         f.Name,
		MimeType:     f.MimeType,
		IsFolder:     f.MimeType == domain.DriveFolderMimeType,
		Size:         f.Size,
		WebViewLink:  f.WebViewLink,
		ModifiedTime: modTime,
	}
}

type cachedTokenSource struct {
	ctx             context.Context
	userID          string
	userRepo        port.UserRepository
	source          oauth2.TokenSource
	mu              sync.Mutex
	lastAccessToken string
}

func (ts *cachedTokenSource) Token() (*oauth2.Token, error) {
	token, err := ts.source.Token()
	if err != nil {
		return nil, err
	}

	ts.mu.Lock()
	changed := token.AccessToken != "" && token.AccessToken != ts.lastAccessToken
	if changed {
		ts.lastAccessToken = token.AccessToken
	}
	ts.mu.Unlock()

	if changed {
		var exp *time.Time
		if !token.Expiry.IsZero() {
			t := token.Expiry
			exp = &t
		}
		_ = ts.userRepo.UpdateGoogleToken(ts.ctx, ts.userID, token.AccessToken, token.RefreshToken, exp)
	}
	return token, nil
}
