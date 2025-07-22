package db

import (
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// User 用户模型
type User struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	Email     string    `gorm:"uniqueIndex:idx_email,length:255;not null" json:"email"`
	Username  string    `gorm:"not null" json:"username"`
	Password  string    `gorm:"not null" json:"-"` // 密码不应该通过JSON返回
	IsActive  bool      `gorm:"default:true" json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DownloadTask 下载任务模型
type DownloadTask struct {
	ID               string    `gorm:"primarykey;type:varchar(36)" json:"id"`
	UserID           *uint     `json:"user_id"`
	URL              string    `gorm:"type:text;not null" json:"url"`
	Filename         string    `gorm:"not null" json:"filename"`
	FilePath         string    `gorm:"not null" json:"file_path"`
	OriginalFilename string    `json:"original_filename"`
	FileSize         int64     `gorm:"default:0" json:"file_size"` // 字节数
	Status           string    `gorm:"type:enum('下载中','已完成','下载失败','已取消');default:'下载中'" json:"status"`
	Progress         int       `gorm:"default:0" json:"progress"` // 0-100
	Speed            float64   `gorm:"default:0" json:"speed"`    // 速度(MB/s)
	CreatedAt        time.Time `json:"created_at"`
	CompletedAt      *time.Time `json:"completed_at"`
	
	User *User `gorm:"foreignKey:UserID" json:"-"`
}

// VerificationCode 验证码模型
type VerificationCode struct {
    ID        uint      `gorm:"primarykey"`
    Email     string    `gorm:"type:varchar(255);not null;index"`
    Code      string    `gorm:"type:varchar(10);not null"`
    IsUsed    bool      `gorm:"default:false"`
    ExpiresAt time.Time `gorm:"not null"`
    CreatedAt time.Time
}

// Setting 系统设置模型
type Setting struct {
	ID           uint      `gorm:"primarykey"`
	SettingKey   string    `gorm:"uniqueIndex;not null;size:50"`
	SettingValue string    `gorm:"type:text;not null"`
	Description  string    `gorm:"type:text"`
	UpdatedAt    time.Time
}

// CleanupLog 文件清理记录
type CleanupLog struct {
	ID        uint      `gorm:"primarykey"`
	FilePath  string    `gorm:"not null"`
	FileSize  int64
	TaskID    string    `gorm:"size:36"`
	Reason    string    `gorm:"type:enum('过期','用户删除','系统清理');not null"`
	CleanedAt time.Time
}

// SetPassword 设置用户密码
func (u *User) SetPassword(password string) error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u.Password = string(hashedPassword)
	return nil
}

// VerifyPassword 验证用户密码
func (u *User) VerifyPassword(password string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password))
	return err == nil
}

// BeforeUpdate 任务状态变更为已完成时更新完成时间
func (dt *DownloadTask) BeforeUpdate(tx *gorm.DB) error {
	if dt.Status == "已完成" {
		now := time.Now()
		dt.CompletedAt = &now
	}
	return nil
} 
// 在 models.go 中添加以下函数

// CreateVerificationCode 创建验证码
func CreateVerificationCode(email, code string) error {
    // 设置15分钟过期
    expiresAt := time.Now().Add(15 * time.Minute)
    
    // 创建新的验证码记录
    verificationCode := &VerificationCode{
        Email:     email,
        Code:      code,
        IsUsed:    false,
        ExpiresAt: expiresAt,
        CreatedAt: time.Now(),
    }
    
    return DB.Create(verificationCode).Error
}

// VerifyCode 验证验证码
func VerifyCode(email, code string) (bool, error) {
    var verificationCode VerificationCode
    
    // 查找未使用且未过期的验证码
    err := DB.Where("email = ? AND code = ? AND is_used = ? AND expires_at > ?",
        email, code, false, time.Now()).First(&verificationCode).Error
    
    if err != nil {
        return false, err
    }
    
    // 标记验证码为已使用
    verificationCode.IsUsed = true
    if err := DB.Save(&verificationCode).Error; err != nil {
        return false, err
    }
    
    return true, nil
}

// CleanExpiredCodes 清理过期的验证码
func CleanExpiredCodes() error {
    return DB.Where("expires_at < ?", time.Now()).Delete(&VerificationCode{}).Error
}