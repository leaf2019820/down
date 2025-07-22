package email

import (
    "github.com/downloader/internal/config"
    "github.com/downloader/internal/db"
    "github.com/downloader/internal/mail"
    "log"
    "math/rand"
    "strings"
    "time"
)

// 保存配置的变量
var cfg *config.Config

func init() {
    rand.Seed(time.Now().UnixNano())
}

// InitEmail 初始化邮件服务
func InitEmail(config *config.Config) {
    cfg = config
    log.Println("邮件服务初始化完成")
}

// SendVerificationCode 发送验证码
func SendVerificationCode(email string) (bool, string) {
    // 生成6位随机验证码
    code := GenerateVerificationCode()
    
    // 保存验证码到数据库
    if err := db.CreateVerificationCode(email, code); err != nil {
        log.Printf("保存验证码失败: %v", err)
        return false, "保存验证码失败，请稍后重试"
    }
    
    // 发送验证码邮件
    err := mail.SendVerificationCodeMail(email, code)
    if err != nil {
        // 检查是否是 short response 错误
        if strings.HasPrefix(err.Error(), "short response:") {
            // 这是一个正常的响应，不是真正的错误
            log.Println("邮件发送成功")
            return true, "验证码已发送，请查收邮件"
        }
        log.Printf("发送验证码邮件失败: %v", err)
        return false, "发送验证码邮件失败，请稍后重试"
    }
    
    return true, "验证码已发送，请查收邮件"
}

// VerifyCode 验证验证码
func VerifyCode(email, code string) (bool, string) {
    // 调用db包中的验证函数
    valid, err := db.VerifyCode(email, code)
    if err != nil {
        log.Printf("验证码验证失败: %v", err)
        return false, "验证码验证失败，请稍后重试"
    }
    
    if !valid {
        return false, "验证码无效或已过期"
    }
    
    return true, "验证码验证成功"
}

// GenerateVerificationCode 生成6位随机验证码
func GenerateVerificationCode() string {
    // 生成6位随机数字
    code := ""
    for i := 0; i < 6; i++ {
        code += string(rune('0' + rand.Intn(10)))
    }
    return code
}