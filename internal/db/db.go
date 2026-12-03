package db

import (
	"database/sql"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/downloader/internal/config"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

// InitDB 初始化数据库连接（容器部署时等待 MySQL 就绪并自动建库）
func InitDB(cfg *config.Config) {
	var gormDB *gorm.DB
	var err error

	deadline := time.Now().Add(120 * time.Second)
	attempt := 0

	for {
		attempt++
		gormDB, err = openDatabase(cfg)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			log.Fatalf("无法连接到数据库（已重试 %d 次）: %v", attempt, err)
		}
		log.Printf("数据库尚未就绪（第 %d 次尝试）: %v，2 秒后重试...", attempt, err)
		time.Sleep(2 * time.Second)
	}

	DB = gormDB

	sqlDB, err := DB.DB()
	if err != nil {
		log.Fatalf("获取数据库连接失败: %v", err)
	}
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetConnMaxLifetime(time.Hour)

	log.Println("数据库连接成功")

	// 必须先修正历史遗留的错误列类型，否则 AutoMigrate 会因
	// "BLOB/TEXT column used in key specification" 直接失败。
	fixLegacyColumnTypes()
	// 旧 status 列是 ENUM，AutoMigrate 改类型时可能因子句不兼容失败，
	// 因此提前把它改成 varchar。
	fixLegacyTaskStatus()

	if err := DB.AutoMigrate(
		&User{}, &File{}, &DownloadTask{}, &Share{},
		&ScheduledTask{}, &APIKey{}, &VerificationCode{}, &Setting{}, &CleanupLog{},
		&Team{}, &TeamMember{}, &StatDaily{},
	); err != nil {
		log.Fatalf("数据库迁移失败: %v", err)
	}

	// AutoMigrate 之后修正旧表约束（列必须先存在）
	fixLegacyTaskSchema()

	if err := migrateLegacy(); err != nil {
		log.Printf("警告：历史数据迁移失败: %v", err)
	}

	initSettings()
}

// openDatabase 连接数据库，库不存在时自动创建
func openDatabase(cfg *config.Config) (*gorm.DB, error) {
	gormConfig := &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	}

	gormDB, err := gorm.Open(mysql.Open(cfg.GetDatabaseDSN()), gormConfig)
	if err == nil {
		return gormDB, nil
	}

	log.Printf("连接数据库 %s 失败: %v，尝试自动创建", cfg.Database.DBName, err)

	serverDB, serverErr := sql.Open("mysql", cfg.GetServerDSN())
	if serverErr != nil {
		return nil, fmt.Errorf("%w（自动建库失败: %v）", err, serverErr)
	}
	defer serverDB.Close()

	if pingErr := serverDB.Ping(); pingErr != nil {
		return nil, fmt.Errorf("%w（无法连接数据库服务: %v）", err, pingErr)
	}

	createSQL := fmt.Sprintf(
		"CREATE DATABASE IF NOT EXISTS `%s` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci",
		cfg.Database.DBName,
	)
	if _, createErr := serverDB.Exec(createSQL); createErr != nil {
		return nil, fmt.Errorf("%w（建库失败: %v）", err, createErr)
	}
	log.Printf("已自动创建数据库: %s", cfg.Database.DBName)

	return gorm.Open(mysql.Open(cfg.GetDatabaseDSN()), gormConfig)
}

// fixLegacyColumnTypes 修正历史遗留的错误列类型。
// 早期版本把 users.email / users.username 建成了 LONGTEXT，
// MySQL 不允许对 TEXT 建唯一索引，会让 AutoMigrate 直接失败。
func fixLegacyColumnTypes() {
	repairs := []struct {
		table, column, definition string
	}{
		{"users", "email", "varchar(255) NOT NULL"},
		{"users", "username", "varchar(64) NOT NULL"},
	}

	for _, r := range repairs {
		var columnType string
		row := DB.Raw(
			"SELECT DATA_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?",
			r.table, r.column,
		).Row()
		if row == nil {
			continue
		}
		if err := row.Scan(&columnType); err != nil {
			continue
		}
		if columnType != "longtext" && columnType != "text" && columnType != "mediumtext" {
			continue
		}

		stmt := fmt.Sprintf("ALTER TABLE `%s` MODIFY COLUMN `%s` %s", r.table, r.column, r.definition)
		if err := DB.Exec(stmt).Error; err != nil {
			log.Printf("修正列类型失败 %s.%s: %v", r.table, r.column, err)
			continue
		}
		log.Printf("已修正列类型 %s.%s (%s -> varchar)", r.table, r.column, columnType)
	}
}

// fixLegacyTaskStatus 把旧版 ENUM 类型的 status 改为 varchar。
// GORM 的 AutoMigrate 在 ENUM 与 varchar 之间切换时容易失败，
// 因此提前处理。
func fixLegacyTaskStatus() {
	if !DB.Migrator().HasTable("download_tasks") {
		return
	}

	var dataType string
	row := DB.Raw(
		"SELECT DATA_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'download_tasks' AND COLUMN_NAME = 'status'",
	).Row()
	if row == nil || row.Scan(&dataType) != nil || dataType != "enum" {
		return
	}

	// 先把超出枚举范围的值收敛为合法值，否则改类型会报错
	DB.Exec("UPDATE download_tasks SET status = '下载失败' WHERE status NOT IN ('下载中','已完成','下载失败','已取消')")
	if err := DB.Exec("ALTER TABLE `download_tasks` MODIFY COLUMN `status` varchar(16) NOT NULL DEFAULT '排队中'").Error; err != nil {
		log.Printf("调整 status 列类型失败: %v", err)
		return
	}
	log.Println("已将 download_tasks.status 从 ENUM 改为 varchar")
}

// fixLegacyTaskSchema 修复旧版 download_tasks 表的遗留约束。
//
// 旧模型有 FilePath（NOT NULL 无默认值）等字段，新模型不再写入，
// 导致插入时报 "Field 'file_path' doesn't have a default value"；
// 同时 status 旧列是 ENUM，新状态值（如"排队中""已暂停"）写入会被截断。
func fixLegacyTaskSchema() {
	if !DB.Migrator().HasTable("download_tasks") {
		return
	}

	// 新模型实际拥有的列，这些必须保持原样。
	// 直接硬编码而不依赖 ColumnTypes：后者在部分驱动下返回空，
	// 会导致判断失效。
	modelCols := map[string]bool{
		"id": true, "user_id": true, "url": true, "filename": true,
		"status": true, "progress": true, "speed": true, "file_size": true,
		"downloaded": true, "resume_url": true, "error_message": true,
		"retry_count": true, "file_id": true, "dedup_of": true,
		"created_at": true, "started_at": true, "completed_at": true,
	}

	// 找出「NOT NULL 且无默认值」的遗留列并放宽为可空。
	// 新版本不再写这些列（如旧版的 file_path / original_filename），
	// 保持 NOT NULL 会让 INSERT 直接失败。
	type colInfo struct {
		Name    string
		ColType string
	}
	var cols []colInfo
	if err := DB.Raw(`
		SELECT COLUMN_NAME AS name, DATA_TYPE AS col_type
		FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE()
		  AND TABLE_NAME = 'download_tasks'
		  AND IS_NULLABLE = 'NO'
		  AND COLUMN_DEFAULT IS NULL
		  AND COLUMN_NAME <> 'id'
	`).Scan(&cols).Error; err != nil {
		log.Printf("读取 download_tasks 列信息失败: %v", err)
		return
	}

	for _, c := range cols {
		if modelCols[strings.ToLower(c.Name)] {
			continue
		}
		stmt := "ALTER TABLE `download_tasks` MODIFY COLUMN `" + c.Name + "` longtext NULL"
		if err := DB.Exec(stmt).Error; err != nil {
			log.Printf("放宽列 %s 失败: %v", c.Name, err)
			continue
		}
		log.Printf("已将遗留列 download_tasks.%s 放宽为可空（原类型 %s）", c.Name, c.ColType)
	}
}

// migrateLegacy 修复历史数据结构与数据
func migrateLegacy() error {
	// 老版本把文件信息直接放在 download_tasks 上，这里补齐新字段的默认值
	statements := []string{
		"UPDATE download_tasks SET completed_at = created_at WHERE status = '已完成' AND completed_at IS NULL",

		// 旧版本曾把 SSE 的英文状态码直接写库，这里统一归一化为中文常量，
		// 否则前端永远显示"下载中"（mapStatus 匹配不上任何分支）。
		"UPDATE download_tasks SET status = '排队中' WHERE status = 'queued'",
		"UPDATE download_tasks SET status = '下载中' WHERE status = 'downloading'",
		"UPDATE download_tasks SET status = '已暂停' WHERE status = 'paused'",
		"UPDATE download_tasks SET status = '已完成' WHERE status = 'completed'",
		"UPDATE download_tasks SET status = '下载失败' WHERE status = 'failed'",
		"UPDATE download_tasks SET status = '已取消' WHERE status = 'cancelled'",
		"UPDATE download_tasks SET status = '已删除' WHERE status = 'deleted'",
	}
	for _, s := range statements {
		if err := DB.Exec(s).Error; err != nil {
			return err
		}
	}

	// 首个用户若系统内还没有管理员，提升为管理员，避免后台无人可进
	var adminCount int64
	DB.Model(&User{}).Where("is_admin = ?", true).Count(&adminCount)
	if adminCount == 0 {
		var first User
		if err := DB.Order("id ASC").First(&first).Error; err == nil {
			DB.Model(&User{}).Where("id = ?", first.ID).Update("is_admin", true)
			log.Printf("已将首个用户 %s 设为管理员", first.Email)
		}
	}

	return nil
}

// 默认系统设置
var defaultSettings = []Setting{
	{SettingKey: "file_retention_hours", SettingValue: "24", Description: "文件保留时间(小时)"},
	{SettingKey: "max_file_size_mb", SettingValue: "2048", Description: "最大允许文件大小(MB)"},
	{SettingKey: "max_concurrent_downloads", SettingValue: "5", Description: "每人最大并发下载数"},
	{SettingKey: "max_global_downloads", SettingValue: "10", Description: "服务器最大并发下载数"},
	{SettingKey: "cleanup_interval_minutes", SettingValue: "60", Description: "清理任务执行间隔(分钟)"},
	{SettingKey: "queue_enabled", SettingValue: "true", Description: "超出并发时排队而不是报错"},
	{SettingKey: "default_storage_quota_mb", SettingValue: "0", Description: "新用户默认配额(MB)，0 表示不限"},
	{SettingKey: "allow_registration", SettingValue: "true", Description: "是否开放注册"},
	{SettingKey: "storage_provider", SettingValue: "local", Description: "存储后端: local | s3"},
	{SettingKey: "s3_endpoint", SettingValue: "", Description: "S3 兼容服务地址，如 oss-cn-hangzhou.aliyuncs.com"},
	{SettingKey: "s3_region", SettingValue: "", Description: "S3 区域"},
	{SettingKey: "s3_bucket", SettingValue: "", Description: "S3 存储桶"},
	{SettingKey: "s3_access_key", SettingValue: "", Description: "S3 AccessKey", Secret: true},
	{SettingKey: "s3_secret_key", SettingValue: "", Description: "S3 SecretKey", Secret: true},
	{SettingKey: "s3_use_ssl", SettingValue: "true", Description: "S3 是否使用 HTTPS"},
	{SettingKey: "s3_path_style", SettingValue: "false", Description: "S3 是否使用 Path-Style 访问"},
	{SettingKey: "amap_api_key", SettingValue: "", Description: "高德地图 API Key（用于显示服务器位置）", Secret: true},
	{SettingKey: "verifymail_url", SettingValue: "", Description: "验证码邮件服务地址，如 https://mail.rxleaf.cn"},
	{SettingKey: "verifymail_key", SettingValue: "", Description: "验证码邮件应用 API Key（ak_ 开头）", Secret: true},
	{SettingKey: "verify_required_register", SettingValue: "true", Description: "注册需要邮箱验证码"},
	{SettingKey: "verify_required_login", SettingValue: "false", Description: "登录需要邮箱验证码"},
	{SettingKey: "allow_password_reset", SettingValue: "true", Description: "允许找回密码"},
	{SettingKey: "segment_count", SettingValue: "4", Description: "分片下载线程数（1 表示关闭）"},
	{SettingKey: "max_speed_mbps", SettingValue: "0", Description: "全局下载限速(MB/s)，0 表示不限"},
	{SettingKey: "trash_retention_days", SettingValue: "7", Description: "回收站保留天数"},
	{SettingKey: "max_team_members", SettingValue: "50", Description: "团队空间最大成员数"},
}

func initSettings() {
	for _, setting := range defaultSettings {
		var count int64
		DB.Model(&Setting{}).Where("setting_key = ?", setting.SettingKey).Count(&count)
		if count == 0 {
			DB.Create(&setting)
		}
	}
}

// GetSettingInt 读取整型系统设置
func GetSettingInt(key string, fallback int) int {
	var setting Setting
	if err := DB.Where("setting_key = ?", key).First(&setting).Error; err != nil {
		return fallback
	}
	if value, err := strconv.Atoi(setting.SettingValue); err == nil && value >= 0 {
		return value
	}
	return fallback
}

// GetSettingString 读取字符串系统设置
func GetSettingString(key, fallback string) string {
	var setting Setting
	if err := DB.Where("setting_key = ?", key).First(&setting).Error; err != nil {
		return fallback
	}
	if setting.SettingValue == "" {
		return fallback
	}
	return setting.SettingValue
}

// GetSettingBool 读取布尔系统设置
func GetSettingBool(key string, fallback bool) bool {
	value := GetSettingString(key, "")
	switch value {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	}
	return fallback
}

// SetSetting 写入系统设置
func SetSetting(key, value string) error {
	return DB.Model(&Setting{}).Where("setting_key = ?", key).
		Updates(map[string]interface{}{"setting_value": value, "updated_at": time.Now()}).Error
}

// AllSettings 读取全部设置（按 key 索引）
func AllSettings() (map[string]Setting, error) {
	var settings []Setting
	if err := DB.Find(&settings).Error; err != nil {
		return nil, err
	}
	result := make(map[string]Setting, len(settings))
	for _, s := range settings {
		result[s.SettingKey] = s
	}
	return result, nil
}

// CleanExpiredCodes 清理过期验证码
func CleanExpiredCodes() error {
	return DB.Where("expires_at < ?", time.Now().Add(-7*24*time.Hour)).Delete(&VerificationCode{}).Error
}
