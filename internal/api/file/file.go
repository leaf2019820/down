package fileapi

import (
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/downloader/internal/db"
	"github.com/downloader/internal/download"
	"github.com/downloader/internal/middleware"
	"github.com/downloader/internal/storage"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 允许在线预览的类型
var previewable = map[string]string{
	"image": "image/",
	"text":  "text/",
	"pdf":   "application/pdf",
	"video": "video/",
	"audio": "audio/",
}

// Preview 在线预览（支持 Range，用于视频拖动）
func Preview(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "文件ID不正确"})
		return
	}

	file, err := findOwnedFile(uint(id), middleware.GetCurrentUser(c))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在或无权访问"})
		return
	}

	if !isPreviewable(file.ContentType, file.Filename) {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "该类型不支持在线预览"})
		return
	}

	serveRange(c, file, file.Filename, false)
}

// Download 下载文件
func Download(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "文件ID不正确"})
		return
	}

	file, err := findOwnedFile(uint(id), middleware.GetCurrentUser(c))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在或无权下载"})
		return
	}

	serveRange(c, file, file.Filename, true)
}

// Raw 支持 ?name= 方式下载（兼容旧前端）
func DownloadByName(c *gin.Context) {
	name := c.Param("filename")
	if strings.TrimSpace(name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "文件名不能为空"})
		return
	}

	user := middleware.GetCurrentUser(c)
	query := db.DB.Model(&db.File{}).Where("filename = ?", name)
	if user != nil {
		query = query.Where("(user_id = ? OR user_id IS NULL)", user.ID)
	} else {
		query = query.Where("user_id IS NULL")
	}

	var file db.File
	if err := query.Order("id DESC").First(&file).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
		return
	}

	serveRange(c, &file, file.Filename, true)
}

// Delete 删除文件及其记录
func Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "文件ID不正确"})
		return
	}

	file, err := findOwnedFile(uint(id), middleware.GetCurrentUser(c))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在或无权删除"})
		return
	}

	manager := storage.Default()
	if manager != nil && manager.Provider() != nil {
		if err := manager.Provider().Delete(c.Request.Context(), file.StorageKey); err != nil {
			log.Printf("删除存储对象失败 %s: %v", file.StorageKey, err)
		}
	}

	// 关联任务标记为已删除，保留历史便于追溯
	db.DB.Model(&db.DownloadTask{}).Where("file_id = ?", file.ID).Update("status", db.StatusDeleted)
	db.DB.Delete(&db.File{}, file.ID)

	db.DB.Create(&db.CleanupLog{
		FilePath:  file.StorageKey,
		FileSize:  file.Size,
		Reason:    db.ReasonUserDelete,
		CleanedAt: time.Now(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "已删除", "id": file.ID})
}

// List 文件列表（支持筛选、排序、分页）
func List(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	query := db.DB.Model(&db.File{}).Where("deleted_at IS NULL")
	if !user.IsAdmin {
		query = query.Where("user_id = ?", user.ID)
	}

	// 筛选
	if user.IsAdmin {
		if uid := c.Query("user_id"); uid != "" {
			query = query.Where("user_id = ?", uid)
		}
	}
	if kw := strings.TrimSpace(c.Query("q")); kw != "" {
		query = query.Where("filename LIKE ?", "%"+kw+"%")
	}
	if kind := c.Query("kind"); kind != "" {
		switch kind {
		case "image":
			query = query.Where("content_type LIKE ?", "image/%")
		case "video":
			query = query.Where("content_type LIKE ?", "video/%")
		case "audio":
			query = query.Where("content_type LIKE ?", "audio/%")
		case "doc":
			query = query.Where("content_type LIKE ? OR content_type LIKE ?", "text/%", "application/pdf")
		}
	}

	// 排序
	switch c.DefaultQuery("sort", "newest") {
	case "oldest":
		query = query.Order("created_at ASC")
	case "largest":
		query = query.Order("size DESC")
	case "smallest":
		query = query.Order("size ASC")
	case "name":
		query = query.Order("filename ASC")
	default:
		query = query.Order("created_at DESC")
	}

	// 分页
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	size, _ := strconv.Atoi(c.DefaultQuery("size", "50"))
	if size < 1 || size > 200 {
		size = 50
	}

	var total int64
	query.Count(&total)

	var files []db.File
	query.Offset((page - 1) * size).Limit(size).Find(&files)

	items := make([]gin.H, 0, len(files))
	for _, file := range files {
		items = append(items, fileJSON(file))
	}

	c.JSON(http.StatusOK, gin.H{
		"items": items,
		"total": total,
		"page":  page,
		"size":  size,
	})
}

func fileJSON(f db.File) gin.H {
	return gin.H{
		"id":            f.ID,
		"filename":      f.Filename,
		"size":          f.Size,
		"content_type":  f.ContentType,
		"sha256":        f.SHA256,
		"provider":      f.Provider,
		"created_at":    f.CreatedAt,
		"expires_at":    f.ExpiresAt,
		"has_thumbnail": f.ThumbnailKey != "",
		"previewable":   isPreviewable(f.ContentType, f.Filename),
	}
}

// BatchDelete 批量移到回收站
func BatchDelete(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	var req struct {
		IDs []uint `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要删除的文件"})
		return
	}

	now := time.Now()
	query := db.DB.Model(&db.File{}).Where("id IN ?", req.IDs)
	if !user.IsAdmin {
		query = query.Where("user_id = ?", user.ID)
	}
	result := query.Update("deleted_at", now)

	c.JSON(http.StatusOK, gin.H{
		"message": "已移到回收站",
		"count":   result.RowsAffected,
		"days":    db.GetSettingInt("trash_retention_days", 7),
	})
}

// Restore 从回收站恢复
func Restore(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	var req struct {
		IDs []uint `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要恢复的文件"})
		return
	}

	query := db.DB.Model(&db.File{}).Where("id IN ?", req.IDs)
	if !user.IsAdmin {
		query = query.Where("user_id = ?", user.ID)
	}
	result := query.Update("deleted_at", nil)

	c.JSON(http.StatusOK, gin.H{"message": "已恢复", "count": result.RowsAffected})
}

// Trash 回收站列表
func Trash(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	query := db.DB.Model(&db.File{}).Where("deleted_at IS NOT NULL")
	if !user.IsAdmin {
		query = query.Where("user_id = ?", user.ID)
	}

	var files []db.File
	query.Order("deleted_at DESC").Limit(200).Find(&files)

	items := make([]gin.H, 0, len(files))
	for _, f := range files {
		item := fileJSON(f)
		item["deleted_at"] = f.DeletedAt
		items = append(items, item)
	}
	c.JSON(http.StatusOK, items)
}

// EmptyTrash 清空回收站
func EmptyTrash(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	query := db.DB.Where("deleted_at IS NOT NULL")
	if !user.IsAdmin {
		query = query.Where("user_id = ?", user.ID)
	}

	var files []db.File
	query.Find(&files)

	provider := storage.Default().Provider()
	removed := 0
	for _, f := range files {
		if provider != nil {
			provider.Delete(c.Request.Context(), f.StorageKey)
			if f.ThumbnailKey != "" {
				provider.Delete(c.Request.Context(), f.ThumbnailKey)
			}
		}
		db.DB.Delete(&db.File{}, f.ID)
		removed++
	}

	c.JSON(http.StatusOK, gin.H{"message": "回收站已清空", "count": removed})
}

// Thumbnail 返回缩略图（不存在时回落到原图）
func Thumbnail(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}

	file, err := findOwnedFile(uint(id), middleware.GetCurrentUser(c))
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	key := file.StorageKey
	if file.ThumbnailKey != "" {
		key = file.ThumbnailKey
	}

	provider := storage.Default().Provider()
	if provider == nil {
		c.Status(http.StatusInternalServerError)
		return
	}

	reader, err := provider.Open(c.Request.Context(), key, 0, 0)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer reader.Close()

	if file.ContentType != "" {
		c.Header("Content-Type", file.ContentType)
	}
	c.Header("Cache-Control", "public, max-age=86400")
	if _, err := io.Copy(c.Writer, reader); err != nil {
		log.Printf("输出缩略图失败: %v", err)
	}
}

// ---------- 内部工具 ----------

// findOwnedFile 查询文件并校验归属
func findOwnedFile(id uint, user *middleware.CurrentUser) (*db.File, error) {
	var file db.File
	if err := db.DB.Where("id = ? AND deleted_at IS NULL", id).First(&file).Error; err != nil {
		return nil, err
	}

	if user == nil {
		if file.UserID != nil {
			return nil, gorm.ErrRecordNotFound
		}
		return &file, nil
	}

	// 管理员可访问全部文件
	if user.IsAdmin {
		return &file, nil
	}
	if file.UserID == nil || *file.UserID != user.ID {
		return nil, gorm.ErrRecordNotFound
	}
	return &file, nil
}

// isPreviewable 判断是否可预览
func isPreviewable(contentType, filename string) bool {
	ct := strings.ToLower(contentType)
	for _, prefix := range previewable {
		if strings.HasPrefix(ct, prefix) {
			return true
		}
	}
	// 按扩展名兜底（很多服务器不回 Content-Type）
	ext := ""
	if idx := strings.LastIndex(filename, "."); idx >= 0 && idx < len(filename)-1 {
		ext = strings.ToLower(filename[idx+1:])
	}
	switch ext {
	case "txt", "md", "json", "log", "csv", "xml", "yml", "yaml", "go", "js", "ts", "css", "html":
		return true
	case "png", "jpg", "jpeg", "gif", "webp", "svg", "bmp", "avif":
		return true
	case "pdf", "mp4", "webm", "ogg", "mp3", "m4a", "wav":
		return true
	}
	return false
}

// serveRange 从存储后端读取并输出，支持 Range
func serveRange(c *gin.Context, file *db.File, downloadName string, attachment bool) {
	manager := storage.Default()
	if manager == nil || manager.Provider() == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "存储后端不可用"})
		return
	}
	provider := manager.Provider()

	if attachment {
		c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+escapeFilename(downloadName))
	} else {
		c.Header("Content-Disposition", "inline; filename*=UTF-8''"+escapeFilename(downloadName))
	}
	if file.ContentType != "" {
		c.Header("Content-Type", file.ContentType)
	}
	c.Header("Accept-Ranges", "bytes")

	// 解析 Range
	var offset, limit int64
	rangeHeader := c.GetHeader("Range")
	if rangeHeader != "" && strings.HasPrefix(rangeHeader, "bytes=") {
		spec := strings.TrimPrefix(rangeHeader, "bytes=")
		parts := strings.SplitN(spec, "-", 2)
		if len(parts) == 2 {
			if parts[0] != "" {
				offset, _ = strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
			}
			if parts[1] != "" {
				end, _ := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
				if end >= offset {
					limit = end - offset + 1
				}
			}
		}
	}

	if offset > 0 || limit > 0 {
		c.Status(http.StatusPartialContent)
		c.Header("Content-Range", formatContentRange(offset, limit, file.Size))
	} else {
		c.Status(http.StatusOK)
	}

	reader, err := provider.Open(c.Request.Context(), file.StorageKey, offset, limit)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "文件已过期或被删除"})
			return
		}
		log.Printf("读取存储对象失败 %s: %v", file.StorageKey, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取文件失败"})
		return
	}
	defer reader.Close()

	if _, err := io.Copy(c.Writer, reader); err != nil {
		log.Printf("输出文件失败: %v", err)
	}
}

func formatContentRange(offset, limit, size int64) string {
	if limit <= 0 {
		return "bytes " + strconv.FormatInt(offset, 10) + "-" + strconv.FormatInt(size-1, 10) + "/" + strconv.FormatInt(size, 10)
	}
	return "bytes " + strconv.FormatInt(offset, 10) + "-" + strconv.FormatInt(offset+limit-1, 10) + "/" + strconv.FormatInt(size, 10)
}

// escapeFilename URL 编码文件名
func escapeFilename(name string) string {
	var b strings.Builder
	for _, c := range []byte(name) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteString("%")
			b.WriteString(strings.ToUpper(strconv.FormatInt(int64(c), 16)))
		}
	}
	return b.String()
}

// 引用 download 包，保持导入有效（供未来扩展使用）
var _ = download.ActiveTaskCount
