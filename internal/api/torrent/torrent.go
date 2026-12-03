package torrent

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/downloader/internal/db"
	"github.com/gin-gonic/gin"
)

// Info 返回当前是否启用了离线下载（BT/磁力）能力
func Info(c *gin.Context) {
	enabled := db.GetSettingBool("torrent_enabled", false)
	aria2 := db.GetSettingString("aria2_rpc", "")

	c.JSON(http.StatusOK, gin.H{
		"enabled": enabled && aria2 != "",
		"aria2":   aria2 != "",
		"magnet":  true,
		"note":    "磁力/种子下载需在管理后台配置 aria2 RPC 地址后启用",
	})
}

// Validate 校验磁力链接格式
func Validate(c *gin.Context) {
	var req struct {
		URL string `json:"url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数不正确"})
		return
	}

	raw := strings.TrimSpace(req.URL)
	if !strings.HasPrefix(strings.ToLower(raw), "magnet:") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不是合法的磁力链接"})
		return
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.Query().Get("xt") == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "磁力链接缺少 xt 参数"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"ok":        true,
		"info_hash": strings.TrimPrefix(parsed.Query().Get("xt"), "urn:btih:"),
		"enabled":   db.GetSettingBool("torrent_enabled", false),
	})
}
