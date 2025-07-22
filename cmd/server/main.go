package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/downloader/internal/api"
	authAPI "github.com/downloader/internal/api/auth"
	"github.com/downloader/internal/auth"
	"github.com/downloader/internal/config"
	"github.com/downloader/internal/db"
	"github.com/downloader/internal/download"
	"github.com/downloader/internal/email"
	"github.com/downloader/internal/storage"
	"github.com/gin-gonic/gin"
	"github.com/downloader/internal/task"
)

func main() {
	// 设置日志
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Println("文件下载器服务启动中...")

	// 加载配置
	cfg := config.LoadConfig()
	log.Printf("配置加载成功，服务将在端口 %d 上启动", cfg.Server.Port)

	// 初始化数据库
	db.InitDB(cfg)

	// 初始化JWT
	auth.InitJWT(cfg)

	// 初始化邮件服务
	email.InitEmail(cfg)

	// 初始化下载引擎
	download.InitDownloader(cfg)

	// 初始化API
	authAPI.InitAuthAPI(cfg)

	// 初始化存储管理器
	storageManager := storage.NewManager(cfg)
	storageManager.Start()
	defer storageManager.Stop()

	// 创建Gin路由
	router := gin.Default()

	// 设置路由
	api.SetupRoutes(router)

	// 启动定时清理任务
	task.StartCleanupTask()

	// 创建HTTP服务器
	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Server.Port),
		Handler: router,
	}

	// 在goroutine中启动服务器，这样它不会阻塞优雅关闭处理
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("启动服务失败: %v", err)
		}
	}()

	log.Printf("服务器已启动，监听端口: %d", cfg.Server.Port)

	// 等待中断信号以优雅地关闭服务器
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("正在关闭服务...")

	log.Println("服务已关闭")
} 