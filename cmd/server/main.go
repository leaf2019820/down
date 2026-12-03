package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	// 内嵌时区数据库：运行镜像不需要安装 tzdata
	_ "time/tzdata"

	"github.com/downloader/internal/api"
	authapi "github.com/downloader/internal/api/auth"
	"github.com/downloader/internal/auth"
	"github.com/downloader/internal/config"
	"github.com/downloader/internal/db"
	"github.com/downloader/internal/download"
	"github.com/downloader/internal/email"
	"github.com/downloader/internal/scheduler"
	"github.com/downloader/internal/storage"
	"github.com/downloader/internal/task"
	"github.com/downloader/internal/verifymail"
	"github.com/gin-gonic/gin"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Println("文件下载器服务启动中...")

	cfg := config.LoadConfig()
	log.Printf("配置加载完成，端口: %d，模式: %s", cfg.Server.Port, cfg.Server.Env)

	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	// 健康检查模式（供容器 HEALTHCHECK 调用）
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(runHealthcheck(cfg.Server.Port))
	}

	db.InitDB(cfg)
	auth.InitJWT(cfg)
	email.InitEmail(cfg)

	// 外部验证码邮件系统（注册/登录/找回密码/变更邮箱）
	verifymail.Init(cfg.VerifyMail.BaseURL, cfg.VerifyMail.APIKey)

	// 存储后端（本地 / S3），管理员可在后台切换
	storageManager := storage.NewManager(cfg)

	download.InitDownloader(cfg)
	authapi.InitAuthAPI(cfg)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	scheduler.Start(ctx)
	task.StartCleanupTask(ctx, cfg)
	storageManager.StartCleanup(ctx)

	router := gin.New()
	if len(cfg.Security.TrustedProxies) > 0 {
		if err := router.SetTrustedProxies(cfg.Security.TrustedProxies); err != nil {
			log.Printf("警告：可信代理配置失败: %v", err)
		}
	} else {
		_ = router.SetTrustedProxies(nil)
	}
	router.Use(gin.Logger(), gin.Recovery())
	api.SetupRoutes(router, cfg)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:           router,
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      0,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("服务器已启动: http://0.0.0.0:%d", cfg.Server.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("启动服务失败: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("收到退出信号，正在关闭...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP 服务关闭异常: %v", err)
	}

	dlCtx, dlCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer dlCancel()
	download.ShutdownDownloader(dlCtx)

	scheduler.Stop()
	cancel()
	log.Println("服务已关闭")
}

// runHealthcheck 请求本机 /api/health
func runHealthcheck(port int) int {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/health", port))
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
