package storage

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/downloader/internal/config"
	"github.com/downloader/internal/db"
)

// Manager 存储管理器：持有当前生效的 Provider，支持管理员在线切换
type Manager struct {
	mu       sync.RWMutex
	provider Provider
	cfg      *config.Config
	errorMsg string
}

var defaultManager *Manager

// NewManager 创建存储管理器并根据配置初始化后端
func NewManager(cfg *config.Config) *Manager {
	m := &Manager{cfg: cfg}
	m.reload()
	defaultManager = m
	return m
}

// Default 返回全局存储管理器
func Default() *Manager {
	return defaultManager
}

// reload 按数据库设置重建 Provider
func (m *Manager) reload() {
	m.mu.Lock()
	defer m.mu.Unlock()

	providerType := db.GetSettingString("storage_provider", db.StorageLocal)

	var provider Provider
	var err error

	switch providerType {
	case db.StorageS3:
		provider, err = NewS3(
			db.GetSettingString("s3_endpoint", ""),
			db.GetSettingString("s3_region", ""),
			db.GetSettingString("s3_bucket", ""),
			db.GetSettingString("s3_access_key", ""),
			db.GetSettingString("s3_secret_key", ""),
			db.GetSettingBool("s3_use_ssl", true),
			db.GetSettingBool("s3_path_style", false),
		)
		if err != nil {
			log.Printf("S3 存储初始化失败，回退到本地存储: %v", err)
			m.errorMsg = err.Error()
			provider, _ = NewLocal(m.cfg.Paths.DownloadDir)
		} else {
			m.errorMsg = ""
		}
	default:
		provider, err = NewLocal(m.cfg.Paths.DownloadDir)
		if err != nil {
			log.Printf("本地存储初始化失败: %v", err)
			m.errorMsg = err.Error()
		}
	}

	m.provider = provider
	if provider != nil {
		log.Printf("存储后端已启用: %s", provider.Name())
	}
}

// Reload 供管理后台保存设置后调用
func (m *Manager) Reload() { m.reload() }

// Provider 获取当前 Provider
func (m *Manager) Provider() Provider {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.provider
}

// Name 当前后端名称
func (m *Manager) Name() string {
	if p := m.Provider(); p != nil {
		return p.Name()
	}
	return "unknown"
}

// Error 最近一次初始化错误
func (m *Manager) Error() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.errorMsg
}

// StartCleanup 启动后台清理协程
func (m *Manager) StartCleanup(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(time.Duration(db.GetSettingInt("cleanup_interval_minutes", 30)) * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.cleanupExpired(ctx)
			}
		}
	}()
}

// cleanupExpired 清理过期文件
func (m *Manager) cleanupExpired(ctx context.Context) {
	var files []db.File
	db.DB.Where("expires_at IS NOT NULL AND expires_at < ?", time.Now()).Limit(500).Find(&files)
	if len(files) == 0 {
		return
	}

	provider := m.Provider()
	removed := 0
	for _, f := range files {
		if provider != nil {
			if err := provider.Delete(ctx, f.StorageKey); err != nil {
				log.Printf("清理文件失败 %s: %v", f.StorageKey, err)
				continue
			}
		}
		db.DB.Create(&db.CleanupLog{
			FilePath:  f.StorageKey,
			FileSize:  f.Size,
			Reason:    db.ReasonExpired,
			CleanedAt: time.Now(),
		})
		db.DB.Delete(&db.File{}, f.ID)
		removed++
	}
	if removed > 0 {
		log.Printf("已清理 %d 个过期文件", removed)
	}
}

// Health 健康检查
func (m *Manager) Health(ctx context.Context) error {
	p := m.Provider()
	if p == nil {
		return ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return p.Health(ctx)
}
