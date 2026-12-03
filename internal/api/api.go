package api

import (
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/downloader/internal/api/admin"
	authapi "github.com/downloader/internal/api/auth"
	"github.com/downloader/internal/api/download"
	extAPI "github.com/downloader/internal/api/ext"
	fileAPI "github.com/downloader/internal/api/file"
	"github.com/downloader/internal/api/monitor"
	schedAPI "github.com/downloader/internal/api/scheduled"
	shareAPI "github.com/downloader/internal/api/share"
	statsAPI "github.com/downloader/internal/api/stats"
	teamAPI "github.com/downloader/internal/api/team"
	torrentAPI "github.com/downloader/internal/api/torrent"
	"github.com/downloader/internal/api/webdav"
	"github.com/downloader/internal/config"
	"github.com/downloader/internal/middleware"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// SetupRoutes 设置全部路由
func SetupRoutes(router *gin.Engine, cfg *config.Config) {
	setupCORS(router, cfg)

	router.Use(middleware.JWTAuth())
	router.Use(middleware.RateLimit(cfg.Security.RateLimitPerMinute))

	// ---------- 静态资源 ----------
	// 前端为 Vite 构建产物，全部落在 ./public
	router.StaticFS("/assets", http.Dir("./public/assets"))
	router.StaticFile("/favicon.ico", "./public/favicon.ico")

	spa := func(c *gin.Context) { c.File("./public/index.html") }
	router.GET("/", spa)
	router.GET("/index.html", spa)
	router.GET("/about", spa)
	router.GET("/admin", spa)
	router.GET("/files", spa)
	router.GET("/shares", spa)
	router.GET("/login", spa)
	router.GET("/register", spa)
	router.GET("/reset", spa)
	router.GET("/account", spa)
	router.GET("/teams", spa)
	router.GET("/trash", spa)
	router.GET("/stats", spa)

	// ---------- 开放接口 ----------
	api := router.Group("/api")
	{
		api.GET("/health", healthHandler)
		api.GET("/status", statusHandler)
		api.GET("/monitor/system", monitor.GetSystemStatus)
		// 访客自身位置（按请求方 IP 查询，独立于服务器位置）
		api.GET("/monitor/visitor", monitor.GetVisitorLocation)

		authGroup := api.Group("/auth")
		{
			authGroup.POST("/send-code", authapi.SendVerificationCode)
			authGroup.POST("/register", authapi.Register)
			authGroup.POST("/login", authapi.Login)
			authGroup.POST("/reset-password", authapi.ResetPassword)
			authGroup.POST("/logout", authapi.Logout)
			authGroup.GET("/config", authapi.PublicConfig)
			authGroup.GET("/check", middleware.RequireAuth(), authapi.CheckAuth)

			// 需要登录的账号操作
			account := authGroup.Group("", middleware.RequireAuth())
			{
				account.POST("/change-password", authapi.ChangePassword)
				account.POST("/change-email", authapi.ChangeEmail)
			}
		}

		// 下载任务
		api.POST("/download", download.StartDownload)
		api.GET("/progress/:taskId", download.GetProgress)
		api.GET("/history", download.GetHistory)
		api.GET("/events", download.Stream)

		task := api.Group("/tasks", middleware.RequireAuth())
		{
			task.POST("/:taskId/pause", download.PauseDownload)
			task.POST("/:taskId/resume", download.ResumeDownload)
			task.POST("/:taskId/retry", download.RetryDownload)
			task.DELETE("/:taskId", download.CancelDownload)
		}

		// 文件
		files := api.Group("/files")
		{
			files.GET("", middleware.RequireAuth(), fileAPI.List)
			files.GET("/:id/preview", fileAPI.Preview)
			files.GET("/:id/thumbnail", fileAPI.Thumbnail)
			files.GET("/:id/download", fileAPI.Download)
			files.GET("/:id/download/:filename", fileAPI.Download)
			files.GET("/by-name/:filename", fileAPI.DownloadByName)
			files.DELETE("/:id", middleware.RequireAuth(), fileAPI.Delete)
		}

		// 回收站
		trash := api.Group("/trash", middleware.RequireAuth())
		{
			trash.GET("", fileAPI.Trash)
			trash.POST("/delete", fileAPI.BatchDelete)
			trash.POST("/restore", fileAPI.Restore)
			trash.DELETE("", fileAPI.EmptyTrash)
		}

		// 分享
		shares := api.Group("/shares")
		{
			shares.GET("/public/:token", shareAPI.Info)
			shares.GET("/public/:token/download", shareAPI.Download)

			authed := shares.Group("", middleware.RequireAuth())
			{
				authed.POST("", shareAPI.Create)
				authed.GET("", shareAPI.List)
				authed.DELETE("/:id", shareAPI.Revoke)
			}
		}

		// 定时任务
		scheduled := api.Group("/scheduled", middleware.RequireAuth())
		{
			scheduled.GET("", schedAPI.List)
			scheduled.POST("", schedAPI.Create)
			scheduled.PATCH("/:id", schedAPI.Update)
			scheduled.DELETE("/:id", schedAPI.Delete)
		}

		// 管理后台
		adminGroup := api.Group("/admin", middleware.RequireAdmin())
		{
			adminGroup.GET("/overview", admin.Overview)
			adminGroup.GET("/settings", admin.GetSettings)
			adminGroup.PUT("/settings", admin.UpdateSettings)
			adminGroup.POST("/cleanup", admin.Cleanup)
			adminGroup.POST("/storage/test", admin.TestStorage)
			adminGroup.GET("/users", admin.ListUsers)
			adminGroup.PATCH("/users/:id", admin.UpdateUser)
			adminGroup.GET("/stats/trend", statsAPI.AdminTrend)
			adminGroup.GET("/audit/sources", admin.AuditSources)
		}

		// 团队空间
		teams := api.Group("/teams", middleware.RequireAuth())
		{
			teams.GET("", teamAPI.List)
			teams.POST("", teamAPI.Create)
			teams.DELETE("/:id", teamAPI.Delete)
			teams.GET("/:id/members", teamAPI.Members)
			teams.POST("/:id/members", teamAPI.AddMember)
			teams.DELETE("/:id/members/:userId", teamAPI.RemoveMember)
		}

		// 统计
		api.GET("/stats/summary", statsAPI.Summary)

		// 浏览器插件
		ext := api.Group("/ext")
		{
			ext.GET("/ping", extAPI.Ping)
			ext.POST("/submit", extAPI.Submit)
			ext.POST("/referer", extAPI.Referer)
		}

		// 磁力/BT
		api.GET("/torrent/info", torrentAPI.Info)
		api.POST("/torrent/validate", torrentAPI.Validate)

		// API Key（所有登录用户可用）
		keys := api.Group("/keys", middleware.RequireAuth())
		{
			keys.GET("", admin.ListKeys)
			keys.POST("", admin.GenerateKey)
			keys.DELETE("/:id", admin.RevokeKey)
		}
	}

	// 分享短链（公开）
	router.GET("/s/:token", spa)

	// WebDAV 只读挂载
	router.Any("/dav/*path", webdav.Handler)

	// ---------- 兜底 ----------
	router.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if c.Request.Method != http.MethodGet || isAPIPath(p) {
			c.JSON(http.StatusNotFound, gin.H{"error": "接口不存在"})
			return
		}
		if file, err := http.Dir("./public").Open(cleanStaticPath(p)); err == nil {
			if info, statErr := file.Stat(); statErr == nil && !info.IsDir() {
				file.Close()
				c.File("./public" + cleanStaticPath(p))
				return
			}
			file.Close()
		}
		// 其余路径交给前端路由
		c.File("./public/index.html")
	})
}

func isAPIPath(p string) bool {
	return strings.HasPrefix(p, "/api") || strings.HasPrefix(p, "/dav")
}

// cleanStaticPath 规范化静态资源路径，阻断路径穿越
func cleanStaticPath(requestPath string) string {
	cleaned := filepath.ToSlash(filepath.Clean("/" + requestPath))
	if strings.Contains(cleaned, "..") {
		return "/"
	}
	return cleaned
}

// setupCORS 跨域策略
func setupCORS(router *gin.Engine, cfg *config.Config) {
	origins := cfg.Security.CORSOrigins

	corsConfig := cors.Config{
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "PROPFIND"},
		AllowHeaders:     []string{"Content-Type", "Authorization", "X-Requested-With", "X-API-Key", "Range", "X-Share-Password"},
		ExposeHeaders:    []string{"Content-Length", "Content-Disposition", "Content-Range", "Accept-Ranges"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}

	if len(origins) == 0 {
		return
	}
	if len(origins) == 1 && origins[0] == "*" {
		corsConfig.AllowAllOrigins = true
	} else {
		corsConfig.AllowOrigins = origins
	}
	router.Use(cors.New(corsConfig))
}

func healthHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":    "ok",
		"timestamp": time.Now().Format(time.RFC3339),
		"version":   "3.0.0",
		"message":   "文件下载器运行正常",
	})
}

func statusHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"service":   "文件下载器",
		"version":   "3.0.0",
		"status":    "running",
		"timestamp": time.Now().Format(time.RFC3339),
	})
}
