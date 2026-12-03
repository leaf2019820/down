package monitor

import (
	"net/http"

	"github.com/downloader/internal/location"
	"github.com/downloader/internal/monitor"
	"github.com/gin-gonic/gin"
)

// GetSystemStatus 获取系统状态API
func GetSystemStatus(c *gin.Context) {
	status, err := monitor.GetSystemStatus()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "获取系统状态失败",
			"details": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, status)
}

// GetVisitorLocation 返回请求方自身的地理位置。
// 与 GetSystemStatus 里的 location 字段区分：
// 后者是服务器所在位置，这里是访客所在位置。
func GetVisitorLocation(c *gin.Context) {
	ip := c.ClientIP()
	loc := location.GetVisitorLocation(ip)

	if loc == nil {
		c.JSON(http.StatusOK, gin.H{
			"ip":       ip,
			"location": nil,
			"message":  "无法定位（可能是内网地址或未配置高德 Key）",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"ip":       ip,
		"location": loc,
	})
}
