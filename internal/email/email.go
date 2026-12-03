package email

import (
	"log"
	"strings"

	"github.com/downloader/internal/config"
	"github.com/downloader/internal/db"
	"github.com/downloader/internal/mail"
)

var cfg *config.Config

// InitEmail 初始化邮件服务
func InitEmail(c *config.Config) {
	cfg = c
	if c.SMTP.DevMode {
		log.Println("邮件服务初始化完成（开发模式：验证码将打印到日志）")
	} else {
		log.Printf("邮件服务初始化完成（SMTP: %s:%d）", c.SMTP.Host, c.SMTP.Port)
	}
}

// SendVerificationCode 发送验证码
func SendVerificationCode(emailAddr string) (bool, string) {
	code, err := db.GenerateVerificationCode()
	if err != nil {
		log.Printf("生成验证码失败: %v", err)
		return false, "生成验证码失败，请稍后重试"
	}

	if err := db.CreateVerificationCode(emailAddr, code); err != nil {
		if err == db.ErrCodeTooFrequent {
			return false, "验证码发送过于频繁，请 1 分钟后再试"
		}
		log.Printf("保存验证码失败: %v", err)
		return false, "保存验证码失败，请稍后重试"
	}

	// 开发模式：不发信，直接打印验证码，保证未配置 SMTP 时也能注册
	if cfg != nil && cfg.SMTP.DevMode {
		log.Printf("=== 开发模式验证码 ===\n邮箱: %s\n验证码: %s\n有效期: %s\n======================",
			emailAddr, code, db.CodeTTL)
		return true, "验证码已生成（开发模式，请查看服务端日志）"
	}

	if err := mail.SendVerificationCodeMail(emailAddr, code); err != nil {
		log.Printf("发送验证码邮件失败: %v", err)
		// QQ 邮箱有时在 QUIT 阶段返回 short response，但邮件其实已发出
		if strings.HasPrefix(err.Error(), "short response:") {
			return true, "验证码已发送，请查收邮件"
		}
		return false, "发送验证码邮件失败，请稍后重试"
	}

	return true, "验证码已发送，请查收邮件"
}

// VerifyCode 验证验证码
func VerifyCode(emailAddr, code string) error {
	return db.VerifyCode(emailAddr, code)
}
