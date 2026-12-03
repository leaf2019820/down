package admin

import (
	"log"
	"net/http"
	"strconv"
	"time"

	authapi "github.com/downloader/internal/api/auth"
	"github.com/downloader/internal/auth"
	"github.com/downloader/internal/db"
	"github.com/downloader/internal/download"
	"github.com/downloader/internal/middleware"
	"github.com/downloader/internal/storage"
	"github.com/gin-gonic/gin"
)

// Overview 后台概览
func Overview(c *gin.Context) {
	var userCount, fileCount, taskCount, shareCount, schedCount int64
	db.DB.Model(&db.User{}).Count(&userCount)
	db.DB.Model(&db.File{}).Count(&fileCount)
	db.DB.Model(&db.DownloadTask{}).Count(&taskCount)
	db.DB.Model(&db.Share{}).Count(&shareCount)
	db.DB.Model(&db.ScheduledTask{}).Count(&schedCount)

	var totalSize struct {
		Total int64
	}
	db.DB.Model(&db.File{}).Select("COALESCE(SUM(size),0) as total").Scan(&totalSize)

	manager := storage.Default()
	health := "ok"
	var lastErr string
	if manager != nil {
		if err := manager.Health(c.Request.Context()); err != nil {
			health = "error"
			lastErr = err.Error()
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"users":          userCount,
		"files":          fileCount,
		"tasks":          taskCount,
		"shares":         shareCount,
		"scheduled":      schedCount,
		"storage_bytes":  totalSize.Total,
		"storage_health": health,
		"storage_error":  lastErr,
	})
}

// GetSettings 读取系统设置（敏感项打码）
func GetSettings(c *gin.Context) {
	settings, err := db.AllSettings()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取设置失败"})
		return
	}

	result := make([]gin.H, 0, len(settings))
	for _, s := range settings {
		value := s.SettingValue
		if s.Secret && value != "" {
			value = "********"
		}
		result = append(result, gin.H{
			"key":         s.SettingKey,
			"value":       value,
			"description": s.Description,
			"secret":      s.Secret,
			"is_set":      s.SettingValue != "",
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"settings":    result,
		"storage":     storageName(),
		"storage_err": storageError(),
	})
}

func storageName() string {
	if m := storage.Default(); m != nil {
		return m.Name()
	}
	return "unknown"
}

func storageError() string {
	if m := storage.Default(); m != nil {
		return m.Error()
	}
	return ""
}

// UpdateSettings 批量更新设置
func UpdateSettings(c *gin.Context) {
	var req struct {
		Settings map[string]string `json:"settings"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Settings) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "没有需要保存的设置"})
		return
	}

	// 打码值表示"不修改"
	saved := 0
	for key, value := range req.Settings {
		var setting db.Setting
		if err := db.DB.Where("setting_key = ?", key).First(&setting).Error; err != nil {
			continue
		}
		if setting.Secret && value == "********" {
			continue
		}
		if err := db.SetSetting(key, value); err != nil {
			log.Printf("保存设置 %s 失败: %v", key, err)
			continue
		}
		saved++
	}

	// 存储后端变更后立即生效
	if m := storage.Default(); m != nil {
		m.Reload()
	}

	// 验证码服务配置变更后重新加载
	if _, ok := req.Settings["verifymail_url"]; ok {
		authapi.ReloadVerifyClient()
	}
	if _, ok := req.Settings["verifymail_key"]; ok {
		authapi.ReloadVerifyClient()
	}

	// 限速变更立即生效
	if _, ok := req.Settings["max_speed_mbps"]; ok {
		download.SetGlobalSpeed(db.GetSettingInt("max_speed_mbps", 0))
	}

	c.JSON(http.StatusOK, gin.H{"message": "已保存", "updated": saved, "storage": storageName()})
}

// ListUsers 用户列表
func ListUsers(c *gin.Context) {
	var users []db.User
	if err := db.DB.Order("id ASC").Find(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取用户失败"})
		return
	}

	items := make([]gin.H, 0, len(users))
	for _, u := range users {
		var used struct{ Total int64 }
		db.DB.Model(&db.File{}).Where("user_id = ?", u.ID).
			Select("COALESCE(SUM(size),0) as total").Scan(&used)

		var count int64
		db.DB.Model(&db.DownloadTask{}).Where("user_id = ?", u.ID).Count(&count)

		items = append(items, gin.H{
			"id":            u.ID,
			"email":         u.Email,
			"username":      u.Username,
			"is_admin":      u.IsAdmin,
			"is_active":     u.IsActive,
			"storage_used":  used.Total,
			"storage_quota": u.StorageQuota,
			"task_count":    count,
			"created_at":    u.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, items)
}

// UpdateUser 修改用户的权限/配额/状态
func UpdateUser(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户ID不正确"})
		return
	}

	var req struct {
		IsAdmin      *bool  `json:"is_admin"`
		IsActive     *bool  `json:"is_active"`
		StorageQuota *int64 `json:"storage_quota"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数不正确"})
		return
	}

	current := middleware.GetCurrentUser(c)
	updates := map[string]interface{}{}
	if req.IsAdmin != nil {
		// 不允许自己取消自己的管理员身份，避免锁死后台
		if current != nil && current.ID == uint(id) && !*req.IsAdmin {
			c.JSON(http.StatusBadRequest, gin.H{"error": "不能取消自己的管理员权限"})
			return
		}
		updates["is_admin"] = *req.IsAdmin
	}
	if req.IsActive != nil {
		if current != nil && current.ID == uint(id) && !*req.IsActive {
			c.JSON(http.StatusBadRequest, gin.H{"error": "不能禁用自己的账号"})
			return
		}
		updates["is_active"] = *req.IsActive
	}
	if req.StorageQuota != nil {
		updates["storage_quota"] = *req.StorageQuota
	}

	if len(updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "没有需要修改的字段"})
		return
	}

	if err := db.DB.Model(&db.User{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "已更新"})
}

// Cleanup 手动触发清理
func Cleanup(c *gin.Context) {
	now := time.Now()
	removed := 0

	var files []db.File
	db.DB.Where("expires_at IS NOT NULL AND expires_at < ?", now).Find(&files)

	manager := storage.Default()
	for _, f := range files {
		if manager != nil && manager.Provider() != nil {
			if err := manager.Provider().Delete(c.Request.Context(), f.StorageKey); err != nil {
				log.Printf("删除存储对象失败 %s: %v", f.StorageKey, err)
				continue
			}
		}
		db.DB.Create(&db.CleanupLog{
			FilePath:  f.StorageKey,
			FileSize:  f.Size,
			Reason:    db.ReasonExpired,
			CleanedAt: now,
		})
		db.DB.Delete(&db.File{}, f.ID)
		removed++
	}

	c.JSON(http.StatusOK, gin.H{"message": "清理完成", "removed": removed})
}

// TestStorage 测试当前存储后端连通性
func TestStorage(c *gin.Context) {
	manager := storage.Default()
	if manager == nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": "存储管理器未初始化"})
		return
	}
	if err := manager.Health(c.Request.Context()); err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": err.Error(), "provider": manager.Name()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "provider": manager.Name()})
}

// GenerateKey 为用户生成 API Key
func GenerateKey(c *gin.Context) {
	current := middleware.GetCurrentUser(c)
	if current == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	var req struct {
		Name string `json:"name"`
	}
	_ = c.ShouldBindJSON(&req)
	if req.Name == "" {
		req.Name = "默认密钥"
	}

	raw, prefix, err := auth.GenerateAPIKey()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成失败"})
		return
	}

	key := db.APIKey{
		UserID:  current.ID,
		Name:    req.Name,
		KeyHash: auth.HashAPIKey(raw),
		Prefix:  prefix,
	}
	if err := db.DB.Create(&key).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败"})
		return
	}

	// 明文只返回一次
	c.JSON(http.StatusOK, gin.H{"id": key.ID, "name": key.Name, "key": raw, "prefix": prefix})
}

// ListKeys 当前用户的 API Key 列表
func ListKeys(c *gin.Context) {
	current := middleware.GetCurrentUser(c)
	if current == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	var keys []db.APIKey
	db.DB.Where("user_id = ?", current.ID).Order("id DESC").Find(&keys)

	items := make([]gin.H, 0, len(keys))
	for _, k := range keys {
		items = append(items, gin.H{
			"id":           k.ID,
			"name":         k.Name,
			"prefix":       k.Prefix,
			"revoked":      k.Revoked,
			"last_used_at": k.LastUsedAt,
			"created_at":   k.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, items)
}

// RevokeKey 吊销 API Key
func RevokeKey(c *gin.Context) {
	current := middleware.GetCurrentUser(c)
	if current == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID 不正确"})
		return
	}

	query := db.DB.Model(&db.APIKey{}).Where("id = ?", id)
	if !current.IsAdmin {
		query = query.Where("user_id = ?", current.ID)
	}
	query.Update("revoked", true)

	c.JSON(http.StatusOK, gin.H{"message": "已吊销"})
}

// AuditSources 下载来源统计（按来源 IP 聚合）
func AuditSources(c *gin.Context) {
	days := 30
	if v := c.Query("days"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 365 {
			days = n
		}
	}
	since := time.Now().AddDate(0, 0, -days)

	type row struct {
		ClientIP string `json:"client_ip"`
		Count    int64  `json:"count"`
		LastSeen string `json:"last_seen"`
	}

	var rows []row
	db.DB.Model(&db.DownloadTask{}).
		Select("client_ip, COUNT(*) as count, MAX(created_at) as last_seen").
		Where("created_at >= ? AND client_ip <> ''", since).
		Group("client_ip").
		Order("count DESC").
		Limit(100).
		Scan(&rows)

	// 汇总
	var total, anonymous int64
	db.DB.Model(&db.DownloadTask{}).Where("created_at >= ?", since).Count(&total)
	db.DB.Model(&db.DownloadTask{}).Where("created_at >= ? AND user_id IS NULL", since).Count(&anonymous)

	var distinct int64
	db.DB.Model(&db.DownloadTask{}).
		Where("created_at >= ? AND client_ip <> ''", since).
		Distinct("client_ip").Count(&distinct)

	c.JSON(http.StatusOK, gin.H{
		"days":          days,
		"total":         total,
		"anonymous":     anonymous,
		"distinct_ips":  distinct,
		"sources":       rows,
	})
}
