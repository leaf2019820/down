package scheduled

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/downloader/internal/db"
	"github.com/downloader/internal/download"
	"github.com/downloader/internal/middleware"
	"github.com/downloader/internal/safeurl"
	"github.com/gin-gonic/gin"
)

// List 定时任务列表
func List(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	query := db.DB.Model(&db.ScheduledTask{}).Order("id DESC")
	if !user.IsAdmin {
		query = query.Where("user_id = ?", user.ID)
	}

	var tasks []db.ScheduledTask
	query.Find(&tasks)

	c.JSON(http.StatusOK, tasks)
}

// Create 创建定时任务
func Create(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	var req struct {
		Name string `json:"name"`
		URL  string `json:"url"`
		Cron string `json:"cron"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数不正确"})
		return
	}

	if strings.TrimSpace(req.URL) == "" || strings.TrimSpace(req.Cron) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "链接与执行时间不能为空"})
		return
	}
	if len(strings.Fields(req.Cron)) != 5 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cron 表达式必须是 5 段，例如 0 3 * * *"})
		return
	}
	if _, err := safeurl.Normalize(req.URL, download.Policy()); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name == "" {
		req.Name = "定时下载"
	}

	uid := user.ID
	item := db.ScheduledTask{
		UserID:  &uid,
		Name:    req.Name,
		URL:     req.URL,
		Cron:    req.Cron,
		Enabled: true,
	}
	if err := db.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败"})
		return
	}
	c.JSON(http.StatusOK, item)
}

// Update 修改/启停定时任务
func Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID 不正确"})
		return
	}

	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	var item db.ScheduledTask
	if err := db.DB.First(&item, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "任务不存在"})
		return
	}
	if !user.IsAdmin && (item.UserID == nil || *item.UserID != user.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	var req struct {
		Name    *string `json:"name"`
		Cron    *string `json:"cron"`
		Enabled *bool   `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数不正确"})
		return
	}

	updates := map[string]interface{}{}
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Cron != nil {
		if len(strings.Fields(*req.Cron)) != 5 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cron 表达式必须是 5 段"})
			return
		}
		updates["cron"] = *req.Cron
	}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}

	if len(updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "没有需要修改的字段"})
		return
	}

	db.DB.Model(&db.ScheduledTask{}).Where("id = ?", id).Updates(updates)
	c.JSON(http.StatusOK, gin.H{"message": "已更新"})
}

// Delete 删除定时任务
func Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID 不正确"})
		return
	}

	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	query := db.DB.Where("id = ?", id)
	if !user.IsAdmin {
		query = query.Where("user_id = ?", user.ID)
	}
	query.Delete(&db.ScheduledTask{})

	c.JSON(http.StatusOK, gin.H{"message": "已删除", "at": time.Now()})
}
