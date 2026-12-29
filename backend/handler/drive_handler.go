package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/usecase"
)

const maxDriveUploadBytes = 25 << 20 // 25MB

// DriveHandler はグループ共有 Google ドライブのアプリ内操作 API を担当する．
type DriveHandler struct {
	driveUC *usecase.DriveUsecase
}

func NewDriveHandler(e *echo.Echo, driveUC *usecase.DriveUsecase, authMW echo.MiddlewareFunc) {
	h := &DriveHandler{driveUC: driveUC}

	g := e.Group("/api/groups/:groupId/drive", authMW)
	g.GET("/files", h.ListFiles)
	g.POST("/folders", h.CreateFolder)
	g.POST("/upload", h.UploadFile)
	g.DELETE("/files/:fileId", h.TrashFile)
}

func (h *DriveHandler) ListFiles(c echo.Context) error {
	folderID := c.QueryParam("folder_id")
	resolvedFolderID, items, err := h.driveUC.ListFiles(c.Request().Context(), c.Param("groupId"), GetUserID(c), folderID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{
		"folder_id": resolvedFolderID,
		"items":     items,
	})
}

func (h *DriveHandler) CreateFolder(c echo.Context) error {
	var req struct {
		ParentID string `json:"parent_id"`
		Name     string `json:"name"`
	}
	if err := c.Bind(&req); err != nil {
		return domain.NewBadRequest("リクエスト形式が不正です")
	}

	item, err := h.driveUC.CreateFolder(c.Request().Context(), c.Param("groupId"), GetUserID(c), req.ParentID, req.Name)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, item)
}

func (h *DriveHandler) UploadFile(c echo.Context) error {
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, maxDriveUploadBytes)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		return domain.NewBadRequest("アップロードするファイルを選択してください（最大 25MB）")
	}

	src, err := fileHeader.Open()
	if err != nil {
		return domain.NewBadRequest("ファイルを開けませんでした")
	}
	defer src.Close()

	parentID := c.FormValue("parent_id")
	mimeType := fileHeader.Header.Get("Content-Type")

	item, err := h.driveUC.UploadFile(
		c.Request().Context(),
		c.Param("groupId"),
		GetUserID(c),
		parentID,
		fileHeader.Filename,
		mimeType,
		src,
	)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, item)
}

func (h *DriveHandler) TrashFile(c echo.Context) error {
	if err := h.driveUC.TrashFile(c.Request().Context(), c.Param("groupId"), GetUserID(c), c.Param("fileId")); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
