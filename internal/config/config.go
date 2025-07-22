package config

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/viper"
)

// Config 保存应用程序配置
type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	JWT      JWTConfig
	Email    EmailConfig
	SMTP     SMTPConfig
	Paths    PathConfig
}

// ServerConfig 服务器配置
type ServerConfig struct {
	Port int
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	DBName   string
}

// JWTConfig JWT配置
type JWTConfig struct {
	Secret    string
	ExpiresIn int // 天数
}

// EmailConfig 邮件配置
type EmailConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	FromName string
}

// SMTPConfig SMTP配置（QQ邮箱）
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	FromName string
}

// PathConfig 文件路径配置
type PathConfig struct {
	DownloadDir string
	UserDir     string
	TempDir     string
}

var config *Config

// LoadConfig 加载配置
func LoadConfig() *Config {
	// 设置配置文件名
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	
	// 添加配置文件路径
	viper.AddConfigPath(".")
	
	// 设置默认值
	setDefaults()
	
	// 尝试加载配置文件
	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			// 配置文件未找到，使用默认值并创建配置文件
			log.Println("配置文件未找到，将使用默认值并创建配置文件")
			createDefaultConfig()
		} else {
			// 配置文件存在但无法加载
			log.Fatalf("加载配置文件失败: %v", err)
		}
	}
	
	// 支持环境变量覆盖
	viper.AutomaticEnv()
	
	// 读取配置到结构体
	config = &Config{}
	
	// 服务器配置
	config.Server.Port = viper.GetInt("server.port")
	
	// 数据库配置
	config.Database.Host = viper.GetString("database.host")
	config.Database.Port = viper.GetInt("database.port")
	config.Database.User = viper.GetString("database.user")
	config.Database.Password = viper.GetString("database.password")
	config.Database.DBName = viper.GetString("database.dbname")
	
	// JWT配置
	config.JWT.Secret = viper.GetString("jwt.secret")
	config.JWT.ExpiresIn = viper.GetInt("jwt.expires_in")
	
	// 邮件配置
	config.Email.Host = viper.GetString("email.host")
	config.Email.Port = viper.GetInt("email.port")
	config.Email.User = viper.GetString("email.user")
	config.Email.Password = viper.GetString("email.password")
	config.Email.FromName = viper.GetString("email.from_name")

	// SMTP配置（QQ邮箱）
	config.SMTP.Host = viper.GetString("smtp.host")
	config.SMTP.Port = viper.GetInt("smtp.port")
	config.SMTP.Username = viper.GetString("smtp.username")
	config.SMTP.Password = viper.GetString("smtp.password")
	config.SMTP.FromName = viper.GetString("smtp.from_name")
	
	// 路径配置
	config.Paths.DownloadDir = viper.GetString("paths.download_dir")
	config.Paths.UserDir = viper.GetString("paths.user_dir")
	config.Paths.TempDir = viper.GetString("paths.temp_dir")
	
	// 确保目录存在
	ensureDirectoriesExist(config)
	
	return config
}

// 设置默认配置
func setDefaults() {
	// 服务器默认配置
	viper.SetDefault("server.port", 3000)
	
	// 数据库默认配置
	viper.SetDefault("database.host", "localhost")
	viper.SetDefault("database.port", 3306)
	viper.SetDefault("database.user", "root")
	viper.SetDefault("database.password", "123456")
	viper.SetDefault("database.dbname", "down")
	
	// JWT默认配置
	viper.SetDefault("jwt.secret", "your-secret-key")
	viper.SetDefault("jwt.expires_in", 7) // 7天
	
	// 邮件默认配置
	viper.SetDefault("email.host", "smtp.example.com")
	viper.SetDefault("email.port", 587)
	viper.SetDefault("email.user", "")
	viper.SetDefault("email.password", "")
	viper.SetDefault("email.from_name", "文件下载器")

	// SMTP配置（QQ邮箱）
	viper.SetDefault("smtp.host", "smtp.qq.com")
	viper.SetDefault("smtp.port", 465)
	viper.SetDefault("smtp.username", "") // 需要在配置文件中设置
	viper.SetDefault("smtp.password", "") // 需要在配置文件中设置授权码
	viper.SetDefault("smtp.from_name", "文件下载器")
	
	// 路径默认配置 - 保持与原项目相同的路径
	viper.SetDefault("paths.download_dir", "./downloads")
	viper.SetDefault("paths.user_dir", "./data/users")
	viper.SetDefault("paths.temp_dir", "./temp")
}

// 创建默认配置文件
func createDefaultConfig() {
	if err := viper.SafeWriteConfig(); err != nil {
		log.Fatalf("无法创建配置文件: %v", err)
	}
}

// 确保必要的目录存在
func ensureDirectoriesExist(config *Config) {
	dirs := []string{
		config.Paths.DownloadDir,
		config.Paths.UserDir,
		config.Paths.TempDir,
	}
	
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			log.Fatalf("无法创建目录 %s: %v", dir, err)
		}
	}
}

// GetDatabaseDSN 返回数据库连接字符串
func (c *Config) GetDatabaseDSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		c.Database.User,
		c.Database.Password,
		c.Database.Host,
		c.Database.Port,
		c.Database.DBName,
	)
}

// Get 获取全局配置
func Get() *Config {
	if config == nil {
		config = LoadConfig()
	}
	return config
}

// GetCurrentYear 获取当前年份
func GetCurrentYear() int {
	return time.Now().Year()
}

// GetAbsolutePath 将相对路径转换为绝对路径
func GetAbsolutePath(relativePath string) string {
	absPath, err := filepath.Abs(relativePath)
	if err != nil {
		return relativePath
	}
	return absPath
} 