package verifymail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// 场景取值（与邮件系统约定）
const (
	SceneRegister = "register" // 注册
	SceneLogin    = "login"    // 登录
	SceneReset    = "reset"    // 找回密码
	SceneChange   = "change"   // 变更/绑定
)

var (
	// ErrNotConfigured 未配置验证码服务
	ErrNotConfigured = errors.New("未配置验证码服务，请联系管理员")
	// ErrInvalidCode 验证码错误
	ErrInvalidCode = errors.New("验证码错误或已过期")
	// ErrRateLimited 发送过于频繁
	ErrRateLimited = errors.New("验证码发送过于频繁，请稍后再试")
)

// Client 外部验证码邮件系统客户端
type Client struct {
	BaseURL string
	APIKey  string
	Enabled bool
	client  *http.Client
}

var defaultClient *Client

// Init 初始化客户端。baseURL 为空或 apiKey 为空时视为未启用。
func Init(baseURL, apiKey string) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	apiKey = strings.TrimSpace(apiKey)

	defaultClient = &Client{
		BaseURL: baseURL,
		APIKey:  apiKey,
		Enabled: baseURL != "" && apiKey != "",
		client:  &http.Client{Timeout: 15 * time.Second},
	}
}

// Enabled 是否已启用外部验证码服务
func Enabled() bool {
	return defaultClient != nil && defaultClient.Enabled
}

// Default 返回全局客户端
func Default() *Client { return defaultClient }

type sendRequest struct {
	Email string `json:"email"`
	Scene string `json:"scene"`
}

type checkRequest struct {
	Email string `json:"email"`
	Scene string `json:"scene"`
	Code  string `json:"code"`
}

type apiResponse struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	Error   string `json:"error"`
}

// Send 发送验证码
func (c *Client) Send(ctx context.Context, email, scene string) error {
	if c == nil || !c.Enabled {
		return ErrNotConfigured
	}

	body, err := json.Marshal(sendRequest{Email: email, Scene: scene})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/verify/send", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", c.APIKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("验证码服务不可达: %w", err)
	}
	defer resp.Body.Close()

	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))

	if resp.StatusCode == http.StatusTooManyRequests {
		return ErrRateLimited
	}
	if resp.StatusCode >= 300 {
		var parsed apiResponse
		if json.Unmarshal(payload, &parsed) == nil {
			if msg := firstNonEmpty(parsed.Error, parsed.Message); msg != "" {
				return fmt.Errorf("%s", msg)
			}
		}
		return fmt.Errorf("验证码发送失败 (HTTP %d)", resp.StatusCode)
	}

	return nil
}

// Check 校验验证码
func (c *Client) Check(ctx context.Context, email, scene, code string) error {
	if c == nil || !c.Enabled {
		return ErrNotConfigured
	}

	body, err := json.Marshal(checkRequest{Email: email, Scene: scene, Code: code})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/verify/check", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", c.APIKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("验证码服务不可达: %w", err)
	}
	defer resp.Body.Close()

	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))

	if resp.StatusCode == http.StatusTooManyRequests {
		return ErrRateLimited
	}
	if resp.StatusCode >= 300 {
		return ErrInvalidCode
	}

	var parsed apiResponse
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return ErrInvalidCode
	}
	if !parsed.OK {
		if parsed.Message != "" && strings.Contains(parsed.Message, "频繁") {
			return ErrRateLimited
		}
		return ErrInvalidCode
	}
	return nil
}

// SendScene 使用全局客户端发送
func SendScene(ctx context.Context, email, scene string) error {
	if Default() == nil {
		return ErrNotConfigured
	}
	return Default().Send(ctx, email, scene)
}

// CheckScene 使用全局客户端校验
func CheckScene(ctx context.Context, email, scene, code string) error {
	if Default() == nil {
		return ErrNotConfigured
	}
	return Default().Check(ctx, email, scene, code)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
