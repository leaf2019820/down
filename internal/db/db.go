package db

import (
	"fmt"
	"log"
	"time"

	"github.com/downloader/internal/config"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

// InitDB 初始化数据库连接
func InitDB(cfg *config.Config) {
	// 拼接数据库连接字符串
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.Database.User,
		cfg.Database.Password,
		cfg.Database.Host,
		cfg.Database.Port,
		cfg.Database.DBName,
	)

	// 配置GORM
	gormConfig := &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	}

	// 尝试连接数据库
	var err error
	DB, err = gorm.Open(mysql.Open(dsn), gormConfig)
	if err != nil {
		log.Fatalf("无法连接到数据库: %v", err)
	}

	// 获取底层的SQL DB对象
	sqlDB, err := DB.DB()
	if err != nil {
		log.Fatalf("获取数据库连接失败: %v", err)
	}

	// 设置连接池参数
	sqlDB.SetMaxIdleConns(10)           // 最大空闲连接数
	sqlDB.SetMaxOpenConns(100)          // 最大打开连接数
	sqlDB.SetConnMaxLifetime(time.Hour) // 连接最大生命周期

	log.Println("数据库连接成功")

	// 自动迁移模型
	err = DB.AutoMigrate(&User{}, &DownloadTask{}, &VerificationCode{}, &Setting{}, &CleanupLog{})
	if err != nil {
		log.Fatalf("数据库迁移失败: %v", err)
	}

	// 初始化系统设置
	initSettings()
}

// 初始化系统设置
func initSettings() {
	settings := []Setting{
		{SettingKey: "file_retention_hours", SettingValue: "24", Description: "文件保留时间(小时)"},
		{SettingKey: "max_file_size_mb", SettingValue: "2048", Description: "最大允许文件大小(MB)"},
		{SettingKey: "max_concurrent_downloads", SettingValue: "5", Description: "最大并发下载数"},
		{SettingKey: "cleanup_interval_minutes", SettingValue: "60", Description: "清理任务执行间隔(分钟)"},
	}

	// 检查设置是否存在，不存在则创建
	for _, setting := range settings {
		var count int64
		DB.Model(&Setting{}).Where("setting_key = ?", setting.SettingKey).Count(&count)
		if count == 0 {
			DB.Create(&setting)
		}
	}
} 