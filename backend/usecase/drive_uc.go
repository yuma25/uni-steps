package usecase

import (
	"bytes"
	"context"
	"io"
	"regexp"
	"strings"

	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

var driveFolderIDRegex = regexp.MustCompile(`drive\.google\.com/drive/(?:u/\d+/)?folders/([a-zA-Z0-9_-]+)`)

// DriveUsecase はグループの共有 Google ドライブに対するファイル一覧・フォルダ作成・アップロード・削除を担当する．
type DriveUsecase struct {
	groupRepo    port.GroupRepository
	driveService port.DriveService
}

func NewDriveUsecase(gr port.GroupRepository, ds port.DriveService) *DriveUsecase {
	return &DriveUsecase{
		groupRepo:    gr,
		driveService: ds,
	}
}

func (uc *DriveUsecase) resolveGroupAndFolder(ctx context.Context, groupID, userID, folderID string) (*domain.Group, string, error) {
	role, err := uc.groupRepo.GetMemberRole(ctx, groupID, userID)
	if err != nil {
		return nil, "", err
	}
	if role == "" {
		return nil, "", domain.NewForbidden("このグループへのアクセス権限がありません")
	}

	group, err := uc.groupRepo.FindByID(ctx, groupID)
	if err != nil {
		return nil, "", err
	}
	if group == nil {
		return nil, "", domain.NewNotFound("グループが見つかりません")
	}
	if group.SharedDriveURL == "" {
		return nil, "", domain.NewBadRequest("グループ設定に共有 Google ドライブ URL が登録されていません")
	}

	rootID := extractDriveFolderID(group.SharedDriveURL)
	if rootID == "" {
		return nil, "", domain.NewBadRequest("共有ドライブ URL からフォルダ ID を読み取れませんでした")
	}

	targetFolderID := strings.TrimSpace(folderID)
	if targetFolderID == "" {
		targetFolderID = rootID
	}
	return group, targetFolderID, nil
}

func (uc *DriveUsecase) ListFiles(ctx context.Context, groupID, userID, folderID string) (string, []*domain.DriveItem, error) {
	group, targetID, err := uc.resolveGroupAndFolder(ctx, groupID, userID, folderID)
	if err != nil {
		return "", nil, err
	}

	items, err := uc.driveService.ListFiles(ctx, userID, targetID)
	if err != nil {
		// 操作者の権限不足時はオーナーのトークンへフォールバック
		if ownerID := findOwnerID(group); ownerID != "" && ownerID != userID {
			if fallbackItems, fbErr := uc.driveService.ListFiles(ctx, ownerID, targetID); fbErr == nil {
				return targetID, fallbackItems, nil
			}
		}
		return "", nil, mapDriveError(err)
	}
	return targetID, items, nil
}

func (uc *DriveUsecase) CreateFolder(ctx context.Context, groupID, userID, parentFolderID, name string) (*domain.DriveItem, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, domain.NewBadRequest("フォルダ名を入力してください")
	}

	group, targetParentID, err := uc.resolveGroupAndFolder(ctx, groupID, userID, parentFolderID)
	if err != nil {
		return nil, err
	}

	item, err := uc.driveService.CreateFolder(ctx, userID, targetParentID, name)
	if err != nil {
		if ownerID := findOwnerID(group); ownerID != "" && ownerID != userID {
			if fallbackItem, fbErr := uc.driveService.CreateFolder(ctx, ownerID, targetParentID, name); fbErr == nil {
				return fallbackItem, nil
			}
		}
		return nil, mapDriveError(err)
	}
	return item, nil
}

func (uc *DriveUsecase) UploadFile(ctx context.Context, groupID, userID, parentFolderID, fileName, mimeType string, content io.Reader) (*domain.DriveItem, error) {
	fileName = strings.TrimSpace(fileName)
	if fileName == "" {
		return nil, domain.NewBadRequest("ファイル名が空です")
	}

	group, targetParentID, err := uc.resolveGroupAndFolder(ctx, groupID, userID, parentFolderID)
	if err != nil {
		return nil, err
	}

	// フォールバック再送に備えてバッファへ読み込み（最大 25MB をハンドラー側で制限）
	data, err := io.ReadAll(content)
	if err != nil {
		return nil, domain.NewBadRequest("ファイルの読み込みに失敗しました")
	}

	item, err := uc.driveService.UploadFile(ctx, userID, targetParentID, fileName, mimeType, bytes.NewReader(data))
	if err != nil {
		if ownerID := findOwnerID(group); ownerID != "" && ownerID != userID {
			if fallbackItem, fbErr := uc.driveService.UploadFile(ctx, ownerID, targetParentID, fileName, mimeType, bytes.NewReader(data)); fbErr == nil {
				return fallbackItem, nil
			}
		}
		return nil, mapDriveError(err)
	}
	return item, nil
}

func (uc *DriveUsecase) TrashFile(ctx context.Context, groupID, userID, fileID string) error {
	group, _, err := uc.resolveGroupAndFolder(ctx, groupID, userID, "")
	if err != nil {
		return err
	}
	if strings.TrimSpace(fileID) == "" {
		return domain.NewBadRequest("fileId は必須です")
	}

	if err := uc.driveService.TrashFile(ctx, userID, fileID); err != nil {
		if ownerID := findOwnerID(group); ownerID != "" && ownerID != userID {
			if fbErr := uc.driveService.TrashFile(ctx, ownerID, fileID); fbErr == nil {
				return nil
			}
		}
		return mapDriveError(err)
	}
	return nil
}

func extractDriveFolderID(url string) string {
	matches := driveFolderIDRegex.FindStringSubmatch(url)
	if len(matches) >= 2 {
		return matches[1]
	}
	return ""
}

func findOwnerID(g *domain.Group) string {
	for _, m := range g.Members {
		if m.Role == domain.RoleOwner {
			return m.UserID
		}
	}
	return ""
}

func mapDriveError(err error) error {
	msg := err.Error()
	if strings.Contains(msg, "accessNotConfigured") || strings.Contains(msg, "has not been used in project") {
		return domain.NewForbidden("Google Cloud Console で「Google Drive API」が有効化されていません。API ライブラリから有効化してください")
	}
	if strings.Contains(msg, "insufficientPermissions") || strings.Contains(msg, "ACCESS_TOKEN_SCOPE_INSUFFICIENT") {
		return domain.NewForbidden("Google ドライブの権限が許可されていません。一度ログアウトして再ログインし、認可画面で Google ドライブのチェックを入れて許可してください")
	}
	if strings.Contains(msg, "403") {
		return domain.NewForbidden("Google ドライブへのアクセスが拒否されました（フォルダの共有権限またはログイン権限を確認してください）: " + msg)
	}
	if strings.Contains(msg, "404") || strings.Contains(msg, "notFound") {
		return domain.NewNotFound("対象の Google ドライブフォルダが見つかりません。共有設定または URL を確認してください")
	}
	return domain.NewBadRequest("Google ドライブ操作に失敗しました: " + msg)
}
