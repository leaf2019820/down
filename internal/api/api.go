package api

import (
	"github.com/downloader/internal/api/auth"
	"github.com/downloader/internal/api/download"
	"github.com/downloader/internal/middleware"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"net/http"
	"time"
)

// SetupRoutes 设置API路由
func SetupRoutes(router *gin.Engine) {
	// 允许跨域
	router.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "DELETE"},
		AllowHeaders:     []string{"Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           24 * time.Hour,
	}))

	// 全局中间件
	router.Use(middleware.JWTAuth())
	
	// 静态文件服务 - 调整顺序，先注册/downloads
	router.StaticFS("/downloads", http.Dir("downloads"))
	
	// 为了兼容前端，添加下载文件的路由
	router.GET("/download-file/:filename", download.DownloadFile)
	
	// API分组
	apiGroup := router.Group("/api")
	{
		// 认证API
		authGroup := apiGroup.Group("/auth")
		{
			authGroup.POST("/send-code", auth.SendVerificationCode)
			authGroup.POST("/register", auth.Register)
			authGroup.POST("/login", auth.Login)
			authGroup.GET("/check", auth.CheckAuth)
		}
	}
	
	// 下载API
	router.POST("/download", download.StartDownload)
	router.GET("/progress/:taskId", download.GetProgress)
	
	// 为了兼容前端，修改取消下载的路由
	router.DELETE("/cancel-download/:taskId", download.CancelDownload)
	
	router.GET("/history", download.GetHistory)
	
	// 为了兼容前端，修改删除记录的路由
	router.DELETE("/delete-record/:id", download.DeleteHistory)
	
	// 静态文件服务 - 映射根目录下的文件
	router.StaticFile("/", "./public/index.html") // 特殊处理根路径
	router.StaticFile("/script.js", "./public/script.js") // 映射根目录下的script.js
	router.StaticFile("/styles.css", "./public/styles.css") // 映射根目录下的styles.css
	router.StaticFile("/bj.png", "./public/bj.png") // 映射根目录下的背景图
	router.StaticFile("/favicon.ico", "./public/favicon.ico") // 网站图标
	
	// 映射目录
	router.Static("/css", "./public/css")
	router.Static("/js", "./public/js")
	router.Static("/auth", "./public/auth")
}