package mail

import (
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"log"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/downloader/internal/config"
)

// SendMail 发送邮件
func SendMail(to, subject, body string) error {
	conf := config.Get()

	if conf.SMTP.Host == "" || conf.SMTP.Username == "" || conf.SMTP.Password == "" {
		return fmt.Errorf("SMTP 配置不完整，请检查 smtp 配置")
	}

	recipients := make([]string, 0, 4)
	for _, recipient := range strings.Split(to, ",") {
		if trimmed := strings.TrimSpace(recipient); trimmed != "" {
			recipients = append(recipients, trimmed)
		}
	}
	if len(recipients) == 0 {
		return fmt.Errorf("收件人为空")
	}

	// 构造邮件内容
	headers := make(map[string]string)
	headers["From"] = fmt.Sprintf("%s <%s>", conf.SMTP.FromName, conf.SMTP.Username)
	headers["To"] = strings.Join(recipients, ", ")
	headers["Subject"] = fmt.Sprintf("=?UTF-8?B?%s?=", base64.StdEncoding.EncodeToString([]byte(subject)))
	headers["MIME-Version"] = "1.0"
	headers["Content-Type"] = "text/html; charset=UTF-8"
	headers["Content-Transfer-Encoding"] = "base64"
	headers["Date"] = time.Now().Format(time.RFC1123Z)

	var message strings.Builder
	for key, value := range headers {
		message.WriteString(fmt.Sprintf("%s: %s\r\n", key, value))
	}
	message.WriteString("\r\n")
	message.WriteString(base64.StdEncoding.EncodeToString([]byte(body)))

	address := fmt.Sprintf("%s:%d", conf.SMTP.Host, conf.SMTP.Port)

	// 465 端口使用隐式 TLS，587/25 端口使用 STARTTLS
	tlsConfig := &tls.Config{
		ServerName: conf.SMTP.Host,
		MinVersion: tls.VersionTLS12,
	}

	var client *smtp.Client

	if conf.SMTP.Port == 465 {
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 15 * time.Second}, "tcp", address, tlsConfig)
		if err != nil {
			return fmt.Errorf("连接到 SMTP 服务器失败: %w", err)
		}
		client, err = smtp.NewClient(conn, conf.SMTP.Host)
		if err != nil {
			conn.Close()
			return fmt.Errorf("创建 SMTP 客户端失败: %w", err)
		}
	} else {
		conn, err := net.DialTimeout("tcp", address, 15*time.Second)
		if err != nil {
			return fmt.Errorf("连接到 SMTP 服务器失败: %w", err)
		}
		client, err = smtp.NewClient(conn, conf.SMTP.Host)
		if err != nil {
			conn.Close()
			return fmt.Errorf("创建 SMTP 客户端失败: %w", err)
		}
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsConfig); err != nil {
				client.Close()
				return fmt.Errorf("启用 STARTTLS 失败: %w", err)
			}
		}
	}
	defer client.Close()

	auth := smtp.PlainAuth("", conf.SMTP.Username, conf.SMTP.Password, conf.SMTP.Host)
	if ok, _ := client.Extension("AUTH"); ok {
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP 认证失败（请检查邮箱与授权码）: %w", err)
		}
	}

	if err := client.Mail(conf.SMTP.Username); err != nil {
		return fmt.Errorf("设置发件人失败: %w", err)
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return fmt.Errorf("设置收件人 %s 失败: %w", recipient, err)
		}
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("获取邮件写入器失败: %w", err)
	}
	if _, err := writer.Write([]byte(message.String())); err != nil {
		return fmt.Errorf("写入邮件内容失败: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("关闭邮件写入器失败: %w", err)
	}

	if err := client.Quit(); err != nil {
		if strings.HasPrefix(err.Error(), "short response:") {
			log.Println("邮件已发送（收到简短响应）")
			return nil
		}
		return fmt.Errorf("退出 SMTP 客户端失败: %w", err)
	}

	return nil
}

// SendVerificationCodeMail 发送验证码邮件
func SendVerificationCodeMail(to, code string) error {
	subject := "文件下载器 - 注册验证码"
	currentYear := config.GetCurrentYear()

	body := fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
<meta charset="UTF-8">
<title>验证码</title>
<style>
body { font-family: Arial, sans-serif; color: #333; line-height: 1.6; }
.container { max-width: 600px; margin: 0 auto; padding: 20px; border: 1px solid #ddd; border-radius: 5px; }
.header { text-align: center; padding: 10px; background-color: #f8f9fa; border-radius: 5px 5px 0 0; }
.content { padding: 20px; }
.code { font-size: 24px; font-weight: bold; text-align: center; margin: 20px 0; padding: 10px; background-color: #f0f0f0; border-radius: 5px; letter-spacing: 5px; }
.footer { text-align: center; padding: 10px; font-size: 12px; color: #999; border-top: 1px solid #eee; }
</style>
</head>
<body>
<div class="container">
  <div class="header"><h2>文件下载器 - 验证码</h2></div>
  <div class="content">
    <p>您好，</p>
    <p>您正在注册文件下载器账号，请使用以下验证码完成注册：</p>
    <div class="code">%s</div>
    <p>该验证码将在 10 分钟后失效，请尽快使用。</p>
    <p>如果您没有进行此操作，请忽略此邮件。</p>
  </div>
  <div class="footer">
    <p>此邮件由系统自动发送，请勿回复。</p>
    <p>&copy; %d 文件下载器</p>
  </div>
</div>
</body>
</html>`, code, currentYear)

	return SendMail(to, subject, body)
}
