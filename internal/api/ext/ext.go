package ext

import (
	"errors"
	"net/http"
	"strings"

	"github.com/downloader/internal/db"
	"github.com/downloader/internal/download"
	"github.com/downloader/internal/middleware"
	"github.com/downloader/internal/safeurl"
	"github.com/gin-gonic/gin"
)

// Submit 浏览器插件提交链接
// 支持 API Key（X-API-Key）或登录态；body: { url, urls? }
func Submit(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "需要认证（API Key 或登录态）"})
		return
	}

	var req struct {
		URL  string   `json:"url"`
		URLs []string `json:"urls"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数不正确"})
		return
	}

	targets := req.URLs
	if req.URL != "" {
		targets = append(targets, req.URL)
	}
	if len(targets) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供下载链接"})
		return
	}

	uid := user.ID
	results := make([]gin.H, 0, len(targets))

	for _, raw := range targets {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}

		if _, err := safeurl.Normalize(raw, download.Policy()); err != nil {
			results = append(results, gin.H{"url": raw, "ok": false, "error": err.Error()})
			continue
		}

		src := download.SourceInfo{
			IP:      c.ClientIP(),
			UA:      c.Request.UserAgent(),
			Referer: c.Request.Referer(),
		}
		taskID, filename, err := download.StartDownload(raw, &uid, src)
		if err != nil {
			results = append(results, gin.H{"url": raw, "ok": false, "error": err.Error()})
			continue
		}
		results = append(results, gin.H{
			"url": raw, "ok": true, "task_id": taskID, "filename": filename,
		})
	}

	c.JSON(http.StatusOK, gin.H{"results": results, "count": len(results)})
}

// Ping 插件健康检查（带 CORS 预检）
func Ping(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"ok":      true,
		"service": "文件下载器",
		"version": "3.0.0",
	})
}

// Referer 统计来源域名（插件上报）
func Referer(c *gin.Context) {
	var req struct {
		Domain string `json:"domain"`
		URL    string `json:"url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数不正确"})
		return
	}
	// 仅记录，不做处理
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

var _ = errors.New
var _ = db.DB
