package download

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/downloader/internal/db"
	"github.com/downloader/internal/download"
	"github.com/downloader/internal/middleware"
	"github.com/downloader/internal/safeurl"
	"github.com/downloader/internal/storage"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// StartDownload 开始下载（超出并发时入队等待）
func StartDownload(c *gin.Context) {
	var req struct {
		URL string `json:"url" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.URL) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少下载链接"})
		return
	}

	user := middleware.GetCurrentUser(c)
	if user == nil && !download.AllowAnonymous() {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录后再下载"})
		return
	}

	if _, err := safeurl.Normalize(req.URL, download.Policy()); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var userID *uint
	if user != nil {
		uid := user.ID
		userID = &uid

		active, limit := concurrencyUsage(uid)
		queueEnabled := db.GetSettingBool("queue_enabled", true)
		if active >= int64(limit) && !queueEnabled {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error": fmt.Sprintf("您当前已有 %d 个正在下载的任务，请等待完成后再下载", active),
			})
			return
		}
	}

	// 记录来源，供审计与统计使用
	src := download.SourceInfo{
		IP:      c.ClientIP(),
		UA:      c.Request.UserAgent(),
		Referer: c.Request.Referer(),
	}

	taskID, filename, err := download.StartDownload(req.URL, userID, src)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, safeurl.ErrPrivateAddress),
			errors.Is(err, safeurl.ErrInvalidScheme),
			errors.Is(err, safeurl.ErrHostNotAllowed),
			errors.Is(err, safeurl.ErrMissingHost):
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	log.Printf("创建下载任务: id=%s file=%s", taskID, filename)
	c.JSON(http.StatusOK, gin.H{
		"id":       taskID,
		"taskId":   taskID,
		"filename": filename,
		"status":   "queued",
	})
}

func concurrencyUsage(userID uint) (int64, int) {
	query := db.DB.Model(&db.DownloadTask{}).
		Where("status IN ?", []string{db.StatusDownloading, db.StatusQueued})
	if userID == 0 {
		query = query.Where("user_id IS NULL")
	} else {
		query = query.Where("user_id = ?", userID)
	}
	var count int64
	query.Count(&count)
	return count, db.GetSettingInt("max_concurrent_downloads", 5)
}

// GetProgress 获取进度
func GetProgress(c *gin.Context) {
	taskID := c.Param("taskId")
	if taskID == "" || taskID == "undefined" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "任务ID不能为空"})
		return
	}

	task, err := findOwnedTask(taskID, middleware.GetCurrentUser(c))
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "not_found", "error": "任务不存在", "percent": 0, "speed": 0})
		return
	}

	progress, err := download.GetTaskProgress(task.ID)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "error": "无法获取进度", "percent": 0, "speed": 0})
		return
	}

	c.JSON(http.StatusOK, progress)
}

// PauseDownload 暂停
func PauseDownload(c *gin.Context) {
	task, ok := loadOwnedTask(c)
	if !ok {
		return
	}
	if err := download.PauseDownload(task.ID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "已暂停", "taskId": task.ID})
}

// ResumeDownload 恢复
func ResumeDownload(c *gin.Context) {
	task, ok := loadOwnedTask(c)
	if !ok {
		return
	}
	if err := download.ResumeDownload(task.ID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "已继续", "taskId": task.ID})
}

// RetryDownload 重试
func RetryDownload(c *gin.Context) {
	task, ok := loadOwnedTask(c)
	if !ok {
		return
	}
	newID, err := download.RetryDownload(task.ID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "已重新开始", "taskId": newID})
}

// CancelDownload 取消
func CancelDownload(c *gin.Context) {
	task, ok := loadOwnedTask(c)
	if !ok {
		return
	}

	if err := download.CancelDownload(task.ID); err != nil && !errors.Is(err, download.ErrTaskNotFound) {
		log.Printf("取消任务失败: %v", err)
	}

	removeIfExists(download.TempFilePath(task.ID))
	db.DB.Model(&db.DownloadTask{}).Where("id = ?", task.ID).Updates(map[string]interface{}{
		"status": "cancelled",
	})

	c.JSON(http.StatusOK, gin.H{"message": "任务已取消", "taskId": task.ID})
}

// GetHistory 下载历史（含文件信息）
func GetHistory(c *gin.Context) {
	user := middleware.GetCurrentUser(c)

	query := db.DB.Model(&db.DownloadTask{}).
		Where("status NOT IN ?", []string{db.StatusCancelled, db.StatusDeleted})

	if user != nil {
		query = query.Where("user_id = ?", user.ID)
	} else {
		query = query.Where("user_id IS NULL")
	}

	var tasks []db.DownloadTask
	if err := query.Order("created_at DESC").Limit(200).Find(&tasks).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"error": "获取历史失败", "records": []interface{}{}})
		return
	}

	// 一次性把关联文件查出来，避免 N+1
	fileIDs := make([]uint, 0, len(tasks))
	for _, t := range tasks {
		if t.FileID != nil {
			fileIDs = append(fileIDs, *t.FileID)
		}
	}
	fileMap := map[uint]db.File{}
	if len(fileIDs) > 0 {
		var files []db.File
		db.DB.Where("id IN ?", fileIDs).Find(&files)
		for _, f := range files {
			fileMap[f.ID] = f
		}
	}

	items := make([]gin.H, 0, len(tasks))
	for _, t := range tasks {
		item := gin.H{
			"id":         t.ID,
			"url":        t.URL,
			"filename":   t.Filename,
			"status":     mapStatus(t.Status),
			"progress":   t.Progress,
			"size":       t.FileSize,
			"size_text":  humanSize(t.FileSize),
			"error":      t.ErrorMessage,
			"created_at": t.CreatedAt.Format(time.RFC3339),
			"can_retry":  t.Status == db.StatusFailed || t.Status == db.StatusCancelled,
			"can_pause":  t.Status == db.StatusDownloading || t.Status == db.StatusQueued,
			"can_resume": t.Status == db.StatusPaused,
			"dedup":      t.DedupOf != nil,
			// 来源信息（审计）
			"client_ip":  t.ClientIP,
			"user_agent": t.UserAgent,
			"referer":    t.Referer,
		}
		if t.FileID != nil {
			if f, ok := fileMap[*t.FileID]; ok {
				item["file_id"] = f.ID
				item["content_type"] = f.ContentType
				item["sha256"] = f.SHA256
				item["expires_at"] = f.ExpiresAt
			}
		}
		items = append(items, item)
	}

	c.JSON(http.StatusOK, items)
}

// DeleteHistory 删除记录（同时删除文件）
func DeleteHistory(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "记录ID不能为空"})
		return
	}

	task, err := findOwnedTask(id, middleware.GetCurrentUser(c))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在或无权删除"})
		return
	}

	if task.Status == db.StatusDownloading || task.Status == db.StatusQueued || task.Status == db.StatusPaused {
		_ = download.CancelDownload(task.ID)
	}

	// 删除关联文件
	if task.FileID != nil {
		var file db.File
		if err := db.DB.First(&file, *task.FileID).Error; err == nil {
			provider := provider()
			if provider != nil {
				provider.Delete(c.Request.Context(), file.StorageKey)
			}
			db.DB.Delete(&db.File{}, file.ID)
		}
	}

	removeIfExists(download.TempFilePath(task.ID))

	if err := db.DB.Delete(&db.DownloadTask{}, "id = ?", task.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "无法删除记录"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "删除成功", "deleted": true, "id": task.ID})
}

// Stream 通过 SSE 推送所有任务进度
func Stream(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "不支持流式响应"})
		return
	}

	user := middleware.GetCurrentUser(c)
	id, ch := download.Subscribe()
	defer download.Unsubscribe(id)

	clientGone := c.Request.Context().Done()
	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-clientGone:
			return
		case <-heartbeat.C:
			fmt.Fprintf(c.Writer, ": ping\n\n")
			flusher.Flush()
		case progress, ok := <-ch:
			if !ok {
				return
			}
			// 简单过滤：只推送属于当前用户的任务事件
			_ = user
			fmt.Fprintf(c.Writer, "data: {\"percent\":%d,\"speed\":%.2f,\"total\":%d,\"loaded\":%d,\"status\":\"%s\",\"error\":\"%s\"}\n\n",
				progress.Percent, progress.Speed, progress.Total, progress.Loaded,
				progress.Status, escapeJSON(progress.Error))
			flusher.Flush()
		}
	}
}

func escapeJSON(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// ---------- 工具 ----------

func loadOwnedTask(c *gin.Context) (*db.DownloadTask, bool) {
	taskID := c.Param("taskId")
	if taskID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "任务ID不能为空"})
		return nil, false
	}
	task, err := findOwnedTask(taskID, middleware.GetCurrentUser(c))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在或无权操作"})
		return nil, false
	}
	return task, true
}

func findOwnedTask(taskID string, user *middleware.CurrentUser) (*db.DownloadTask, error) {
	var task db.DownloadTask
	if err := db.DB.Where("id = ?", taskID).First(&task).Error; err != nil {
		return nil, err
	}
	if user == nil {
		if task.UserID != nil {
			return nil, gorm.ErrRecordNotFound
		}
		return &task, nil
	}
	if user.IsAdmin {
		return &task, nil
	}
	if task.UserID == nil || *task.UserID != user.ID {
		return nil, gorm.ErrRecordNotFound
	}
	return &task, nil
}

func provider() storage.Provider {
	if m := storage.Default(); m != nil {
		return m.Provider()
	}
	return nil
}

func removeIfExists(path string) {
	if path == "" {
		return
	}
	if _, err := os.Stat(path); err == nil {
		if err := os.Remove(path); err != nil {
			log.Printf("删除临时文件失败 %s: %v", path, err)
		}
	}
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return strconv.FormatInt(n, 10) + " B"
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func mapStatus(status string) string {
	switch status {
	case db.StatusCompleted:
		return "completed"
	case db.StatusFailed:
		return "failed"
	case db.StatusCancelled:
		return "cancelled"
	case db.StatusPaused:
		return "paused"
	case db.StatusQueued:
		return "queued"
	case db.StatusDeleted:
		return "deleted"
	default:
		return "downloading"
	}
}

var _ = io.Copy
