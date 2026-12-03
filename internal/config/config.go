package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/viper"
)

// Config 保存应用程序配置
type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	JWT      JWTConfig
	SMTP     SMTPConfig
	Paths    PathConfig
	Amap     AmapConfig
	Security SecurityConfig
	// VerifyMail 外部验证码邮件系统
	VerifyMail VerifyMailConfig
}

// VerifyMailConfig 外部验证码服务
type VerifyMailConfig struct {
	// BaseURL 服务地址，如 https://mail.rxleaf.cn
	BaseURL string
	// APIKey 应用凭证（ak_ 开头）
	APIKey string
}

// ServerConfig 服务器配置
type ServerConfig struct {
	Port int
	Env  string // development | production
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

// SMTPConfig SMTP邮件配置
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	FromName string
	// DevMode 开启后不真正发信，验证码会打印到日志
	// 未配置 SMTP 账号时自动开启，保证一键部署后注册流程可用
	DevMode bool
}

// PathConfig 文件路径配置
type PathConfig struct {
	DataDir     string
	DownloadDir string
	UserDir     string
	TempDir     string
}

// AmapConfig 高德地图API配置
type AmapConfig struct {
	APIKey string
}

// SecurityConfig 安全与运行参数
type SecurityConfig struct {
	CORSOrigins            []string
	TrustedProxies         []string
	RateLimitPerMinute     int
	MaxConcurrentDownloads int
	MaxFileSizeMB          int
	FileRetentionHours     int
	CleanupIntervalMinutes int
	AllowAnonymousDownload bool
	AllowPrivateIPDownload bool
	AllowedHosts           []string
	TokenMaxAgeMinutes     int
}

var (
	config   *Config
	loadOnce sync.Once
)

// IsProduction 是否生产环境
func (c *Config) IsProduction() bool {
	return strings.EqualFold(c.Server.Env, "production")
}

// LoadConfig 加载配置（只执行一次，可安全地并发调用）
func LoadConfig() *Config {
	loadOnce.Do(func() {
		config = load()
	})
	return config
}

// Get 获取全局配置
func Get() *Config {
	if config == nil {
		return LoadConfig()
	}
	return config
}

func load() *Config {
	if file := firstNonEmpty(os.Getenv("CONFIG_FILE"), os.Getenv("CONFIG_PATH")); file != "" {
		viper.SetConfigFile(file)
	} else {
		viper.SetConfigName("config")
		viper.SetConfigType("yaml")
		viper.AddConfigPath(".")
		viper.AddConfigPath("/app")
		viper.AddConfigPath("./configs")
	}

	setDefaults()

	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			log.Println("未找到 config.yaml，使用默认值 + 环境变量启动。")
			log.Println("提示：容器内不包含 config.yaml（避免携带凭据），配置请用 .env 环境变量或管理后台。")
		} else {
			log.Printf("读取配置文件失败（将使用默认值 / 环境变量）: %v", err)
		}
	} else {
		log.Printf("配置文件已加载: %s", viper.ConfigFileUsed())
	}

	// 环境变量优先级最高：必须在读取配置文件之后再覆盖
	applyEnvOverrides()

	cfg := &Config{}
	cfg.Server.Port = viper.GetInt("server.port")
	cfg.Server.Env = viper.GetString("server.env")

	cfg.Database.Host = viper.GetString("database.host")
	cfg.Database.Port = viper.GetInt("database.port")
	cfg.Database.User = viper.GetString("database.user")
	cfg.Database.Password = viper.GetString("database.password")
	cfg.Database.DBName = viper.GetString("database.dbname")

	cfg.JWT.Secret = viper.GetString("jwt.secret")
	cfg.JWT.ExpiresIn = viper.GetInt("jwt.expires_in")

	cfg.SMTP.Host = viper.GetString("smtp.host")
	cfg.SMTP.Port = viper.GetInt("smtp.port")
	cfg.SMTP.Username = viper.GetString("smtp.username")
	cfg.SMTP.Password = viper.GetString("smtp.password")
	cfg.SMTP.FromName = viper.GetString("smtp.from_name")
	cfg.SMTP.DevMode = viper.GetBool("smtp.dev_mode")

	cfg.Paths.DataDir = viper.GetString("paths.data_dir")
	cfg.Paths.DownloadDir = viper.GetString("paths.download_dir")
	cfg.Paths.UserDir = viper.GetString("paths.user_dir")
	cfg.Paths.TempDir = viper.GetString("paths.temp_dir")

	cfg.Amap.APIKey = viper.GetString("amap.api_key")

	cfg.VerifyMail.BaseURL = viper.GetString("verifymail.base_url")
	cfg.VerifyMail.APIKey = viper.GetString("verifymail.api_key")

	cfg.Security.CORSOrigins = splitList(viper.GetString("security.cors_origins"))
	cfg.Security.TrustedProxies = splitList(viper.GetString("security.trusted_proxies"))
	cfg.Security.AllowedHosts = splitList(viper.GetString("security.allowed_hosts"))
	cfg.Security.RateLimitPerMinute = viper.GetInt("security.rate_limit_per_minute")
	cfg.Security.MaxConcurrentDownloads = viper.GetInt("security.max_concurrent_downloads")
	cfg.Security.MaxFileSizeMB = viper.GetInt("security.max_file_size_mb")
	cfg.Security.FileRetentionHours = viper.GetInt("security.file_retention_hours")
	cfg.Security.CleanupIntervalMinutes = viper.GetInt("security.cleanup_interval_minutes")
	cfg.Security.AllowAnonymousDownload = viper.GetBool("security.allow_anonymous_download")
	cfg.Security.AllowPrivateIPDownload = viper.GetBool("security.allow_private_ip_download")
	cfg.Security.TokenMaxAgeMinutes = viper.GetInt("security.token_max_age_minutes")

	ensureDirectoriesExist(cfg)

	// JWT 密钥：未配置时自动生成并持久化，保证容器重启后已签发的 token 依然有效
	if strings.TrimSpace(cfg.JWT.Secret) == "" {
		secret, err := loadOrCreateJWTSecret(cfg.Paths.DataDir)
		if err != nil {
			log.Printf("警告：生成 JWT 密钥失败: %v", err)
			cfg.JWT.Secret = randomHex(32)
		}
		cfg.JWT.Secret = secret
		log.Println("未配置 JWT 密钥，已自动生成并保存到数据目录")
	}

	// 未配置 SMTP 账号时自动进入开发模式（验证码打印到日志），保证开箱可用
	if strings.TrimSpace(cfg.SMTP.Username) == "" || strings.TrimSpace(cfg.SMTP.Password) == "" {
		if !viper.IsSet("smtp.dev_mode") {
			cfg.SMTP.DevMode = true
		}
		if !cfg.SMTP.DevMode {
			log.Println("警告：SMTP 账号或授权码为空，邮件验证码将无法发送")
		}
	}

	normalize(cfg)
	return cfg
}

// normalize 修正常见的配置错误
func normalize(cfg *Config) {
	if cfg.Server.Port <= 0 || cfg.Server.Port > 65535 {
		cfg.Server.Port = 3000
	}
	if cfg.JWT.ExpiresIn <= 0 {
		cfg.JWT.ExpiresIn = 7
	}
	if cfg.Database.Port <= 0 {
		cfg.Database.Port = 3306
	}
	cfg.Paths.DataDir = absPath(cfg.Paths.DataDir)
	cfg.Paths.DownloadDir = absPath(cfg.Paths.DownloadDir)
	cfg.Paths.UserDir = absPath(cfg.Paths.UserDir)
	cfg.Paths.TempDir = absPath(cfg.Paths.TempDir)
	if cfg.Security.RateLimitPerMinute < 0 {
		cfg.Security.RateLimitPerMinute = 0
	}
	if cfg.Security.MaxConcurrentDownloads <= 0 {
		cfg.Security.MaxConcurrentDownloads = 5
	}
	if cfg.Security.MaxFileSizeMB <= 0 {
		cfg.Security.MaxFileSizeMB = 2048
	}
	if cfg.Security.FileRetentionHours <= 0 {
		cfg.Security.FileRetentionHours = 24
	}
	if cfg.Security.CleanupIntervalMinutes <= 0 {
		cfg.Security.CleanupIntervalMinutes = 60
	}
	if cfg.SMTP.Port <= 0 {
		cfg.SMTP.Port = 465
	}
	if cfg.SMTP.FromName == "" {
		cfg.SMTP.FromName = "文件下载器"
	}
}

// setDefaults 默认值
func setDefaults() {
	viper.SetDefault("server.port", 3000)
	viper.SetDefault("server.env", "development")

	viper.SetDefault("database.host", "127.0.0.1")
	viper.SetDefault("database.port", 3306)
	viper.SetDefault("database.user", "root")
	viper.SetDefault("database.password", "")
	viper.SetDefault("database.dbname", "down")

	viper.SetDefault("jwt.expires_in", 7)

	viper.SetDefault("smtp.host", "smtp.qq.com")
	viper.SetDefault("smtp.port", 465)
	viper.SetDefault("smtp.from_name", "文件下载器")

	viper.SetDefault("paths.data_dir", "./data")
	viper.SetDefault("paths.download_dir", "./downloads")
	viper.SetDefault("paths.user_dir", "./data/users")
	viper.SetDefault("paths.temp_dir", "./temp")

	viper.SetDefault("amap.api_key", "")

	viper.SetDefault("verifymail.base_url", "")
	viper.SetDefault("verifymail.api_key", "")

	viper.SetDefault("security.cors_origins", "")
	viper.SetDefault("security.trusted_proxies", "")
	viper.SetDefault("security.allowed_hosts", "")
	viper.SetDefault("security.rate_limit_per_minute", 120)
	viper.SetDefault("security.max_concurrent_downloads", 5)
	viper.SetDefault("security.max_file_size_mb", 2048)
	viper.SetDefault("security.file_retention_hours", 24)
	viper.SetDefault("security.cleanup_interval_minutes", 60)
	viper.SetDefault("security.allow_anonymous_download", true)
	viper.SetDefault("security.allow_private_ip_download", false)
	viper.SetDefault("security.token_max_age_minutes", 0)
}

// applyEnvOverrides 环境变量覆盖配置文件（容器部署时只需要环境变量）
func applyEnvOverrides() {
	bindString("server.env", "SERVER_ENV", "APP_ENV", "GIN_MODE")
	bindInt("server.port", "SERVER_PORT", "PORT", "APP_PORT")

	bindString("database.host", "DB_HOST", "DATABASE_HOST", "MYSQL_HOST")
	bindInt("database.port", "DB_PORT", "DATABASE_PORT", "MYSQL_PORT")
	bindString("database.user", "DB_USER", "DATABASE_USER", "MYSQL_USER")
	bindString("database.password", "DB_PASSWORD", "DATABASE_PASSWORD", "MYSQL_PASSWORD")
	bindString("database.dbname", "DB_NAME", "DATABASE_NAME", "MYSQL_DATABASE")

	bindString("jwt.secret", "JWT_SECRET")
	bindInt("jwt.expires_in", "JWT_EXPIRES_IN")

	bindString("smtp.host", "SMTP_HOST", "MAIL_HOST")
	bindInt("smtp.port", "SMTP_PORT", "MAIL_PORT")
	bindString("smtp.username", "SMTP_USERNAME", "SMTP_USER", "MAIL_USERNAME")
	bindString("smtp.password", "SMTP_PASSWORD", "SMTP_PASS", "MAIL_PASSWORD")
	bindString("smtp.from_name", "SMTP_FROM_NAME", "MAIL_FROM_NAME")
	bindBool("smtp.dev_mode", "SMTP_DEV_MODE")

	bindString("paths.data_dir", "DATA_DIR")
	bindString("paths.download_dir", "DOWNLOAD_DIR")
	bindString("paths.user_dir", "USER_DIR")
	bindString("paths.temp_dir", "TEMP_DIR")

	bindString("amap.api_key", "AMAP_API_KEY")

	bindString("verifymail.base_url", "VERIFY_MAIL_URL", "VERIFYMAIL_BASE_URL")
	bindString("verifymail.api_key", "VERIFY_MAIL_KEY", "VERIFYMAIL_API_KEY")

	bindString("security.cors_origins", "CORS_ORIGINS", "CORS_ALLOW_ORIGINS")
	bindString("security.trusted_proxies", "TRUSTED_PROXIES")
	bindString("security.allowed_hosts", "ALLOWED_HOSTS")
	bindInt("security.rate_limit_per_minute", "RATE_LIMIT_PER_MINUTE", "RATE_LIMIT_REQUESTS")
	bindInt("security.max_concurrent_downloads", "MAX_CONCURRENT_DOWNLOADS")
	bindInt("security.max_file_size_mb", "MAX_FILE_SIZE_MB")
	bindInt("security.file_retention_hours", "FILE_RETENTION_HOURS")
	bindInt("security.cleanup_interval_minutes", "CLEANUP_INTERVAL_MINUTES")
	bindBool("security.allow_anonymous_download", "ALLOW_ANONYMOUS_DOWNLOAD")
	bindBool("security.allow_private_ip_download", "ALLOW_PRIVATE_IP_DOWNLOAD")
	bindInt("security.token_max_age_minutes", "TOKEN_MAX_AGE_MINUTES")
}

func bindString(key string, envNames ...string) {
	if value, ok := lookupEnv(envNames...); ok {
		viper.Set(key, value)
	}
}

func bindInt(key string, envNames ...string) {
	if value, ok := lookupEnv(envNames...); ok {
		if parsed, err := strconv.Atoi(value); err == nil {
			viper.Set(key, parsed)
		}
	}
}

func bindBool(key string, envNames ...string) {
	if value, ok := lookupEnv(envNames...); ok {
		switch strings.ToLower(value) {
		case "1", "true", "yes", "on":
			viper.Set(key, true)
		case "0", "false", "no", "off":
			viper.Set(key, false)
		}
	}
}

func lookupEnv(names ...string) (string, bool) {
	for _, name := range names {
		if value, ok := os.LookupEnv(name); ok {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				return trimmed, true
			}
		}
	}
	return "", false
}

func splitList(raw string) []string {
	var result []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// ensureDirectoriesExist 确保必要的目录存在
func ensureDirectoriesExist(cfg *Config) {
	for _, dir := range []string{
		cfg.Paths.DataDir,
		cfg.Paths.DownloadDir,
		cfg.Paths.UserDir,
		cfg.Paths.TempDir,
	} {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Printf("警告：无法创建目录 %s: %v", dir, err)
		}
	}
}

func loadOrCreateJWTSecret(dataDir string) (string, error) {
	if dataDir == "" {
		return randomHex(32), nil
	}
	path := filepath.Join(dataDir, ".jwt_secret")
	if data, err := os.ReadFile(path); err == nil {
		if secret := strings.TrimSpace(string(data)); secret != "" {
			return secret, nil
		}
	}
	secret := randomHex(32)
	if err := os.WriteFile(path, []byte(secret), 0o600); err != nil {
		return secret, err
	}
	return secret, nil
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

// GetDatabaseDSN 返回数据库连接字符串（不含库名，用于建库）
func (c *Config) GetDatabaseDSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local&multiStatements=true",
		c.Database.User,
		c.Database.Password,
		c.Database.Host,
		c.Database.Port,
		c.Database.DBName,
	)
}

// GetServerDSN 返回不带库名的连接串
func (c *Config) GetServerDSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/?charset=utf8mb4&parseTime=True&loc=Local&multiStatements=true",
		c.Database.User,
		c.Database.Password,
		c.Database.Host,
		c.Database.Port,
	)
}

// GetCurrentYear 获取当前年份
func GetCurrentYear() int {
	return time.Now().Year()
}

// GetAbsolutePath 将相对路径转换为绝对路径
func GetAbsolutePath(relativePath string) string {
	return absPath(relativePath)
}

func absPath(path string) string {
	if path == "" {
		return path
	}
	if resolved, err := filepath.Abs(path); err == nil {
		return resolved
	}
	return path
}
