package storage

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/downloader/internal/config"
	"github.com/downloader/internal/db"
)

// Manager 文件存储管理器
type Manager struct {
	config *config.Config
	stopCh chan struct{}
}

// NewManager 创建一个新的存储管理器
func NewManager(cfg *config.Config) *Manager {
	return &Manager{
		config: cfg,
		stopCh: make(chan struct{}),
	}
}

// Start 启动管理器
func (m *Manager) Start() {
	// 确保目录存在
	m.ensureDirectories()

	// 启动文件清理任务
	go m.startCleanupTask()

	log.Println("存储管理器已启动")
}

// Stop 停止管理器
func (m *Manager) Stop() {
	close(m.stopCh)
	log.Println("存储管理器已停止")
}

// 确保目录存在
func (m *Manager) ensureDirectories() {
	dirs := []string{
		m.config.Paths.DownloadDir,
		m.config.Paths.UserDir,
		m.config.Paths.TempDir,
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			log.Printf("无法创建目录 %s: %v", dir, err)
		}
	}
}

// 启动文件清理任务
func (m *Manager) startCleanupTask() {
	for {
		// 获取清理间隔设置
		var setting db.Setting
		var cleanupInterval int64 = 60 // 默认60分钟
		
		if err := db.DB.Where("setting_key = ?", "cleanup_interval_minutes").First(&setting).Error; err == nil {
			if val, err := strconv.ParseInt(setting.SettingValue, 10, 64); err == nil {
				cleanupInterval = val
			}
		}

		// 执行清理
		m.cleanupExpiredFiles()
		
		// 设置下次运行时间
		select {
		case <-time.After(time.Duration(cleanupInterval) * time.Minute):
			// 继续执行
		case <-m.stopCh:
			// 停止信号
			return
		}
	}
}

// 清理过期文件
func (m *Manager) cleanupExpiredFiles() {
	log.Println("开始清理过期文件...")

	// 获取文件保留时间设置
	var setting db.Setting
	var retentionHours int64 = 24 // 默认24小时
	
	if err := db.DB.Where("setting_key = ?", "file_retention_hours").First(&setting).Error; err == nil {
		if val, err := strconv.ParseInt(setting.SettingValue, 10, 64); err == nil {
			retentionHours = val
		}
	}

	// 获取过期文件
	var tasks []db.DownloadTask
	expireTime := time.Now().Add(-time.Duration(retentionHours) * time.Hour)
	
	// 查询已完成且超过保留时间的下载任务
	if err := db.DB.Where("status = ? AND completed_at < ?", "已完成", expireTime).Find(&tasks).Error; err != nil {
		log.Printf("查询过期文件失败: %v", err)
		return
	}

	log.Printf("找到 %d 个过期文件", len(tasks))
	
	for _, task := range tasks {
		// 检查文件是否存在
		if _, err := os.Stat(task.FilePath); err == nil {
			// 文件存在，删除
			if err := os.Remove(task.FilePath); err != nil {
				log.Printf("删除文件失败 %s: %v", task.FilePath, err)
				continue
			}
			
			// 记录删除日志
			cleanupLog := db.CleanupLog{
				FilePath: task.FilePath,
				FileSize: task.FileSize,
				TaskID:   task.ID,
				Reason:   "过期",
				CleanedAt: time.Now(),
			}
			
			if err := db.DB.Create(&cleanupLog).Error; err != nil {
				log.Printf("记录清理日志失败: %v", err)
			}
			
			// 更新任务状态
			db.DB.Model(&task).Update("status", "已删除")
			
			log.Printf("已删除过期文件: %s", task.FilePath)
		}
	}
	
	log.Println("清理过期文件完成")
	
	// 清理空目录
	m.cleanupEmptyDirs()
}

// 清理空目录
func (m *Manager) cleanupEmptyDirs() {
	// 清理用户目录中的空目录
	userDirs, err := os.ReadDir(m.config.Paths.UserDir)
	if err != nil {
		log.Printf("读取用户目录失败: %v", err)
		return
	}
	
	for _, dir := range userDirs {
		if dir.IsDir() {
			dirPath := filepath.Join(m.config.Paths.UserDir, dir.Name())
			if isEmpty, _ := isDirEmpty(dirPath); isEmpty {
				// 检查用户是否仍存在
				var count int64
				db.DB.Model(&db.User{}).Where("username = ?", dir.Name()).Count(&count)
				if count == 0 {
					// 用户不存在，可以删除目录
					if err := os.RemoveAll(dirPath); err != nil {
						log.Printf("删除空目录失败 %s: %v", dirPath, err)
					} else {
						log.Printf("已删除空目录: %s", dirPath)
					}
				}
			}
		}
	}
}

// 检查目录是否为空
func isDirEmpty(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	
	_, err = f.Readdirnames(1)
	if err != nil {
		if err.Error() == "EOF" {
			return true, nil
		}
		return false, err
	}
	
	return false, nil
} 