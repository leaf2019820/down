package db

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// ==================== 常量 ====================

// 任务状态
const (
	StatusQueued      = "排队中"
	StatusDownloading = "下载中"
	StatusPaused      = "已暂停"
	StatusCompleted   = "已完成"
	StatusFailed      = "下载失败"
	StatusCancelled   = "已取消"
	StatusDeleted     = "已删除"
)

// 清理原因
const (
	ReasonExpired    = "过期"
	ReasonUserDelete = "用户删除"
	ReasonSystem     = "系统清理"
)

// 存储类型
const (
	StorageLocal = "local"
	StorageS3    = "s3"
)

// ==================== 模型 ====================

// User 用户模型
type User struct {
	ID uint `gorm:"primarykey" json:"id"`
	// 注意：必须显式声明 type。写成 uniqueIndex:xxx,length:N 时，
	// GORM 会把 length 当作"索引前缀长度"而不是列长度，
	// 导致列被建成 LONGTEXT，MySQL 报 1170 (BLOB/TEXT column used in key specification)。
	Email        string    `gorm:"type:varchar(255);uniqueIndex:idx_email;not null" json:"email"`
	Username     string    `gorm:"type:varchar(64);uniqueIndex:idx_username;not null" json:"username"`
	Password     string    `gorm:"not null" json:"-"`
	IsActive     bool      `gorm:"default:true" json:"is_active"`
	IsAdmin      bool      `gorm:"default:false" json:"is_admin"`
	StorageQuota int64     `gorm:"default:0" json:"storage_quota"` // 字节，0 = 不限
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// File 磁盘/云端上的一个实际文件（与下载任务解耦，便于秒传与分享）
type File struct {
	ID     uint  `gorm:"primarykey" json:"id"`
	UserID *uint `gorm:"index" json:"user_id"` // nil 表示匿名
	// TeamID 非空表示归属团队空间
	TeamID      *uint  `gorm:"index" json:"team_id"`
	Filename    string `gorm:"not null" json:"filename"`
	StorageKey  string `gorm:"type:text;not null" json:"-"` // 后端内部路径
	Provider    string `gorm:"type:varchar(16);default:'local'" json:"provider"`
	Size        int64  `gorm:"default:0" json:"size"`
	ContentType string `gorm:"type:varchar(128)" json:"content_type"`
	// ThumbnailKey 图片缩略图的存储键（可选）
	ThumbnailKey string     `gorm:"type:text" json:"-"`
	SHA256       string     `gorm:"type:varchar(64);index" json:"sha256"`
	RefCount     int        `gorm:"default:1" json:"ref_count"`
	ExpiresAt    *time.Time `gorm:"index" json:"expires_at"`
	// DeletedAt 非空表示在回收站中
	DeletedAt *time.Time `gorm:"index" json:"deleted_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// DownloadTask 一次下载行为
type DownloadTask struct {
	ID     string `gorm:"primarykey;type:varchar(36)" json:"id"`
	UserID *uint  `gorm:"index" json:"user_id"`
	URL    string `gorm:"type:text;not null" json:"url"`

	// 下载时预期的文件名（File 创建前用于展示）
	Filename string `gorm:"not null" json:"filename"`

	Status   string  `gorm:"type:varchar(16);default:'排队中';index" json:"status"`
	Progress int     `gorm:"default:0" json:"progress"`
	Speed    float64 `gorm:"default:0" json:"speed"`
	FileSize int64   `gorm:"default:0" json:"file_size"`

	// 已下载字节数与分片信息，用于断点续传
	Downloaded int64  `gorm:"default:0" json:"downloaded"`
	ResumeURL  string `gorm:"type:text" json:"-"`

	ErrorMessage string `gorm:"type:text" json:"error_message"`
	RetryCount   int    `gorm:"default:0" json:"retry_count"`

	// 关联产出文件
	FileID *uint `gorm:"index" json:"file_id"`
	File   *File `gorm:"foreignKey:FileID" json:"file,omitempty"`

	// 秒传命中的文件（不产生新 File 记录）
	DedupOf *uint `json:"dedup_of,omitempty"`

	// 来源信息（审计用）：发起该下载的请求方
	ClientIP  string `gorm:"type:varchar(64);index" json:"client_ip"`
	UserAgent string `gorm:"type:varchar(255)" json:"user_agent"`
	Referer   string `gorm:"type:varchar(255)" json:"referer"`

	CreatedAt   time.Time  `json:"created_at"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
}

// Share 分享链接
type Share struct {
	ID        uint       `gorm:"primarykey" json:"id"`
	Token     string     `gorm:"uniqueIndex;size:32;not null" json:"token"`
	FileID    uint       `gorm:"index;not null" json:"file_id"`
	UserID    *uint      `gorm:"index" json:"user_id"`
	ExpiresAt *time.Time `json:"expires_at"`
	MaxDown   int        `gorm:"default:0" json:"max_downloads"` // 0 = 不限
	DownCount int        `gorm:"default:0" json:"download_count"`
	Password  string     `json:"-"`
	CreatedAt time.Time  `json:"created_at"`
	File      *File      `gorm:"foreignKey:FileID" json:"file,omitempty"`
}

// ScheduledTask 定时下载任务
type ScheduledTask struct {
	ID        uint       `gorm:"primarykey" json:"id"`
	UserID    *uint      `gorm:"index" json:"user_id"`
	Name      string     `gorm:"not null" json:"name"`
	URL       string     `gorm:"type:text;not null" json:"url"`
	Cron      string     `gorm:"size:64;not null" json:"cron"` // 5 段 cron
	Enabled   bool       `gorm:"default:true" json:"enabled"`
	LastRunAt *time.Time `json:"last_run_at"`
	LastError string     `gorm:"type:text" json:"last_error"`
	RunCount  int        `gorm:"default:0" json:"run_count"`
	CreatedAt time.Time  `json:"created_at"`
}

// APIKey 开放 API 密钥
type APIKey struct {
	ID         uint       `gorm:"primarykey" json:"id"`
	UserID     uint       `gorm:"index;not null" json:"user_id"`
	Name       string     `gorm:"size:64;not null" json:"name"`
	KeyHash    string     `gorm:"uniqueIndex;size:64;not null" json:"-"`
	Prefix     string     `gorm:"size:12;not null" json:"prefix"`
	LastUsedAt *time.Time `json:"last_used_at"`
	Revoked    bool       `gorm:"default:false" json:"revoked"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Team 团队空间：多人共享文件
type Team struct {
	ID          uint      `gorm:"primarykey" json:"id"`
	Name        string    `gorm:"size:64;not null" json:"name"`
	OwnerID     uint      `gorm:"index;not null" json:"owner_id"`
	Description string    `gorm:"type:text" json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// TeamMember 团队成员
type TeamMember struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	TeamID    uint      `gorm:"uniqueIndex:idx_team_user;not null" json:"team_id"`
	UserID    uint      `gorm:"uniqueIndex:idx_team_user;not null" json:"user_id"`
	Role      string    `gorm:"size:16;default:'member'" json:"role"` // owner | member
	CreatedAt time.Time `json:"created_at"`
}

// VerificationCode 验证码模型
type VerificationCode struct {
	ID        uint      `gorm:"primarykey"`
	Email     string    `gorm:"type:varchar(255);not null;index"`
	Code      string    `gorm:"type:varchar(10);not null"`
	IsUsed    bool      `gorm:"default:false"`
	Attempts  int       `gorm:"default:0"`
	ExpiresAt time.Time `gorm:"not null"`
	CreatedAt time.Time
}

// Setting 系统设置模型（管理员后台可改）
type Setting struct {
	ID           uint   `gorm:"primarykey"`
	SettingKey   string `gorm:"uniqueIndex;not null;size:64"`
	SettingValue string `gorm:"type:text;not null"`
	Description  string `gorm:"type:text"`
	Secret       bool   `gorm:"default:false"` // 为 true 时 API 不回传明文
	UpdatedAt    time.Time
}

// StatDaily 每日统计
type StatDaily struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	Date      string    `gorm:"size:10;uniqueIndex;not null" json:"date"` // YYYY-MM-DD
	Downloads int64     `gorm:"default:0" json:"downloads"`
	BytesIn   int64     `gorm:"default:0" json:"bytes_in"`
	BytesOut  int64     `gorm:"default:0" json:"bytes_out"`
	NewUsers  int64     `gorm:"default:0" json:"new_users"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CleanupLog 文件清理记录
type CleanupLog struct {
	ID        uint   `gorm:"primarykey"`
	FilePath  string `gorm:"type:text;not null"`
	FileSize  int64  `json:"file_size"`
	TaskID    string `gorm:"size:36"`
	Reason    string `gorm:"type:varchar(16);not null"`
	CleanedAt time.Time
}

// ==================== 用户 ====================

// SetPassword 设置用户密码
func (u *User) SetPassword(password string) error {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u.Password = string(hashed)
	return nil
}

// VerifyPassword 验证用户密码
func (u *User) VerifyPassword(password string) bool {
	if u.Password == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password)) == nil
}

// ==================== 验证码 ====================

const (
	CodeTTL          = 10 * time.Minute
	CodeMaxAttempts  = 5
	CodeSendInterval = 60 * time.Second
)

var (
	ErrCodeTooFrequent     = errors.New("验证码发送过于频繁，请稍后再试")
	ErrCodeNotFound        = errors.New("验证码无效或已过期")
	ErrCodeTooManyAttempts = errors.New("验证码错误次数过多，请重新获取")
)

// CreateVerificationCode 创建验证码
func CreateVerificationCode(email, code string) error {
	now := time.Now()

	if err := checkSendRate(email, now); err != nil {
		return err
	}

	if err := DB.Model(&VerificationCode{}).
		Where("email = ? AND is_used = ?", email, false).
		Update("is_used", true).Error; err != nil {
		return err
	}

	return DB.Create(&VerificationCode{
		Email:     email,
		Code:      code,
		IsUsed:    false,
		ExpiresAt: now.Add(CodeTTL),
		CreatedAt: now,
	}).Error
}

func checkSendRate(email string, now time.Time) error {
	var latest VerificationCode
	err := DB.Where("email = ?", email).Order("created_at DESC").First(&latest).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if now.Sub(latest.CreatedAt) < CodeSendInterval {
		return ErrCodeTooFrequent
	}
	return nil
}

// VerifyCode 校验验证码
func VerifyCode(email, code string) error {
	var record VerificationCode

	err := DB.Where("email = ? AND is_used = ? AND expires_at > ?", email, false, time.Now()).
		Order("created_at DESC").First(&record).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCodeNotFound
		}
		return err
	}

	if record.Attempts >= CodeMaxAttempts {
		return ErrCodeTooManyAttempts
	}

	if record.Code != code {
		DB.Model(&VerificationCode{}).Where("id = ?", record.ID).Update("attempts", record.Attempts+1)
		return ErrCodeNotFound
	}

	return DB.Model(&VerificationCode{}).Where("id = ?", record.ID).Update("is_used", true).Error
}

// GenerateVerificationCode 生成 6 位数字验证码
func GenerateVerificationCode() (string, error) {
	max := big.NewInt(1000000)
	value, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", fmt.Errorf("生成验证码失败: %w", err)
	}
	return fmt.Sprintf("%06d", value.Int64()), nil
}

// ==================== 通用工具 ====================

// RandomToken 生成随机十六进制令牌
func RandomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
