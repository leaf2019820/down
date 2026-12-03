package share

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/downloader/internal/db"
	"github.com/downloader/internal/middleware"
	"github.com/downloader/internal/storage"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Create 创建分享链接
func Create(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	var req struct {
		FileID       uint   `json:"file_id"`
		ExpiresHours int    `json:"expires_hours"` // 0 = 永久
		MaxDownloads int    `json:"max_downloads"` // 0 = 不限
		Password     string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.FileID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要分享的文件"})
		return
	}

	var file db.File
	if err := db.DB.First(&file, req.FileID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
		return
	}
	if !user.IsAdmin && (file.UserID == nil || *file.UserID != user.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "只能分享自己的文件"})
		return
	}

	token, err := db.RandomToken(12)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成分享链接失败"})
		return
	}

	var expiresAt *time.Time
	if req.ExpiresHours > 0 {
		t := time.Now().Add(time.Duration(req.ExpiresHours) * time.Hour)
		expiresAt = &t
	}

	password := ""
	if req.Password != "" {
		password = req.Password
	}

	s := db.Share{
		Token:     token,
		FileID:    file.ID,
		UserID:    &user.ID,
		ExpiresAt: expiresAt,
		MaxDown:   req.MaxDownloads,
		Password:  password,
	}
	if err := db.DB.Create(&s).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存分享失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":         s.ID,
		"token":      s.Token,
		"url":        "/s/" + s.Token,
		"expires_at": s.ExpiresAt,
		"password":   password != "",
	})
}

// List 列出当前用户的分享
func List(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	query := db.DB.Model(&db.Share{}).Order("id DESC")
	if !user.IsAdmin {
		query = query.Where("user_id = ?", user.ID)
	}

	var shares []db.Share
	query.Find(&shares)

	items := make([]gin.H, 0, len(shares))
	for _, s := range shares {
		var file db.File
		db.DB.First(&file, s.FileID)
		items = append(items, gin.H{
			"id":             s.ID,
			"token":          s.Token,
			"url":            "/s/" + s.Token,
			"filename":       file.Filename,
			"size":           file.Size,
			"expires_at":     s.ExpiresAt,
			"download_count": s.DownCount,
			"max_downloads":  s.MaxDown,
			"has_password":   s.Password != "",
			"created_at":     s.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, items)
}

// Revoke 删除分享
func Revoke(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID 不正确"})
		return
	}

	query := db.DB.Where("id = ?", id)
	if !user.IsAdmin {
		query = query.Where("user_id = ?", user.ID)
	}
	if err := query.Delete(&db.Share{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

// Info 公开查询分享信息（不暴露真实路径）
func Info(c *gin.Context) {
	s, file, err := resolveShare(c)
	if err != nil {
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"filename":     file.Filename,
		"size":         file.Size,
		"content_type": file.ContentType,
		"expires_at":   s.ExpiresAt,
		"has_password": s.Password != "",
		"previewable":  true,
	})
}

// Download 通过分享链接下载
func Download(c *gin.Context) {
	s, file, err := resolveShare(c)
	if err != nil {
		return
	}

	if s.Password != "" {
		if c.Query("password") != s.Password && c.GetHeader("X-Share-Password") != s.Password {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "需要访问密码"})
			return
		}
	}

	if s.MaxDown > 0 && s.DownCount >= s.MaxDown {
		c.JSON(http.StatusGone, gin.H{"error": "分享链接的下载次数已用完"})
		return
	}

	db.DB.Model(&db.Share{}).Where("id = ?", s.ID).Update("down_count", gorm.Expr("down_count + 1"))

	manager := storage.Default()
	if manager == nil || manager.Provider() == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "存储后端不可用"})
		return
	}

	reader, err := manager.Provider().Open(c.Request.Context(), file.StorageKey, 0, 0)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "文件已过期"})
			return
		}
		log.Printf("读取分享文件失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取文件失败"})
		return
	}
	defer reader.Close()

	// 分享下载不暴露真实文件名与路径：使用分享名
	c.Header("Content-Disposition", "attachment; filename=\"download\"")
	if file.ContentType != "" {
		c.Header("Content-Type", file.ContentType)
	}
	c.Header("Content-Length", strconv.FormatInt(file.Size, 10))
	http.ServeContent(c.Writer, c.Request, "download", s.CreatedAt, readerAsSeeker(reader, file.Size))
}

// resolveShare 校验分享有效并返回
func resolveShare(c *gin.Context) (*db.Share, *db.File, error) {
	token := c.Param("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "分享链接无效"})
		return nil, nil, errors.New("invalid token")
	}

	var s db.Share
	if err := db.DB.Where("token = ?", token).First(&s).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "分享链接不存在或已失效"})
		return nil, nil, err
	}

	if s.ExpiresAt != nil && time.Now().After(*s.ExpiresAt) {
		c.JSON(http.StatusGone, gin.H{"error": "分享链接已过期"})
		return nil, nil, errors.New("expired")
	}

	var file db.File
	if err := db.DB.First(&file, s.FileID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "文件已被删除"})
		return nil, nil, err
	}

	return &s, &file, nil
}

// readerAsSeeker 包装成 io.ReadSeeker 供 ServeContent 使用
func readerAsSeeker(r interface{ Read([]byte) (int, error) }, size int64) *sliceReadSeeker {
	return &sliceReadSeeker{r: r, size: size}
}

type sliceReadSeeker struct {
	r      interface{ Read([]byte) (int, error) }
	size   int64
	offset int64
}

func (s *sliceReadSeeker) Read(p []byte) (int, error) { return s.r.Read(p) }

func (s *sliceReadSeeker) Seek(offset int64, whence int) (int64, error) {
	// 分享下载不做随机读取，直接返回当前位置
	if whence == 0 {
		s.offset = offset
	} else if whence == 1 {
		s.offset += offset
	}
	return s.offset, nil
}
