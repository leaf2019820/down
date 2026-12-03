package auth

import (
	"context"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/downloader/internal/api/stats"
	"github.com/downloader/internal/auth"
	"github.com/downloader/internal/config"
	"github.com/downloader/internal/db"
	"github.com/downloader/internal/middleware"
	"github.com/downloader/internal/verifymail"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var (
	cfg *config.Config

	emailPattern = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)
	// 密码：8~72 位可见字符，且需同时包含字母和数字
	passwordPattern = regexp.MustCompile(`^[\x21-\x7E]{8,72}$`)
)

// InitAuthAPI 初始化认证 API
func InitAuthAPI(c *config.Config) {
	cfg = c
	reloadVerifyClient()
}

// reloadVerifyClient 依据数据库设置重建验证码客户端
func reloadVerifyClient() {
	baseURL := db.GetSettingString("verifymail_url", "")
	apiKey := db.GetSettingString("verifymail_key", "")
	if baseURL == "" || apiKey == "" {
		// 回落到配置文件 / 环境变量
		baseURL = cfg.VerifyMail.BaseURL
		apiKey = cfg.VerifyMail.APIKey
	}
	verifymail.Init(baseURL, apiKey)
	log.Printf("验证码服务: %s", statusText())
}

// ReloadVerifyClient 供管理后台保存设置后调用
func ReloadVerifyClient() { reloadVerifyClient() }

func statusText() string {
	if verifymail.Enabled() {
		return "已启用（" + verifymail.Default().BaseURL + "）"
	}
	return "未配置（无法注册/找回密码）"
}

// ==================== 验证码 ====================

// SendVerificationCode 发送验证码
// body: { email, scene }
func SendVerificationCode(c *gin.Context) {
	var req struct {
		Email string `json:"email"`
		Scene string `json:"scene"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "邮箱不能为空"})
		return
	}

	emailAddr := normalizeEmail(req.Email)
	if !isValidEmail(emailAddr) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "邮箱格式不正确"})
		return
	}

	scene := normalizeScene(req.Scene)
	if scene == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "未知的验证码场景"})
		return
	}

	// 场景前置校验
	switch scene {
	case verifymail.SceneRegister:
		if !db.GetSettingBool("allow_registration", true) {
			c.JSON(http.StatusForbidden, gin.H{"error": "当前未开放注册"})
			return
		}
		if userExists(emailAddr) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "该邮箱已注册"})
			return
		}
	case verifymail.SceneReset:
		if !db.GetSettingBool("allow_password_reset", true) {
			c.JSON(http.StatusForbidden, gin.H{"error": "当前未开放找回密码"})
			return
		}
		if !userExists(emailAddr) {
			// 不暴露邮箱是否注册，统一提示
			c.JSON(http.StatusOK, gin.H{"message": "如果该邮箱已注册，验证码已发送"})
			return
		}
	case verifymail.SceneLogin:
		if !userExists(emailAddr) {
			c.JSON(http.StatusOK, gin.H{"message": "如果该邮箱已注册，验证码已发送"})
			return
		}
	case verifymail.SceneChange:
		if middleware.GetCurrentUser(c) == nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
			return
		}
	}

	if !verifymail.Enabled() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "验证码服务未配置，请联系管理员"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	if err := verifymail.SendScene(ctx, emailAddr, scene); err != nil {
		handleVerifyError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "验证码已发送，请查收邮件"})
}

// ==================== 注册 ====================

// Register 用户注册
func Register(c *gin.Context) {
	var req struct {
		Email    string `json:"email"`
		Code     string `json:"code"`
		Password string `json:"password"`
		Username string `json:"username"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数不正确"})
		return
	}

	if !db.GetSettingBool("allow_registration", true) {
		c.JSON(http.StatusForbidden, gin.H{"error": "当前未开放注册"})
		return
	}

	emailAddr := normalizeEmail(req.Email)
	if !isValidEmail(emailAddr) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "邮箱格式不正确"})
		return
	}
	if err := validatePassword(req.Password); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if userExists(emailAddr) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "该邮箱已注册"})
		return
	}

	if db.GetSettingBool("verify_required_register", true) {
		code := strings.TrimSpace(req.Code)
		if len(code) != 6 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请输入 6 位验证码"})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
		defer cancel()
		if err := verifymail.CheckScene(ctx, emailAddr, verifymail.SceneRegister, code); err != nil {
			handleVerifyError(c, err)
			return
		}
	}

	username := strings.TrimSpace(req.Username)
	if username == "" {
		username = strings.Split(emailAddr, "@")[0]
	}
	username = sanitizeUsername(username)
	if username == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名不合法"})
		return
	}

	isFirstUser := countUsers() == 0
	user := &db.User{
		Email:    emailAddr,
		Username: uniqueUsername(username),
		IsAdmin:  isFirstUser,
	}
	if err := user.SetPassword(req.Password); err != nil {
		log.Printf("生成密码哈希失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "注册失败，请稍后重试"})
		return
	}
	if err := db.DB.Create(user).Error; err != nil {
		log.Printf("创建用户失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "注册失败，请稍后重试"})
		return
	}

	if isFirstUser {
		log.Printf("首个用户 %s 已自动设为管理员", user.Email)
	}

	stats.RecordNewUser()

	c.JSON(http.StatusOK, gin.H{"message": "注册成功", "is_admin": user.IsAdmin})
}

// ==================== 登录 ====================

// Login 密码登录，或验证码登录
func Login(c *gin.Context) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数不正确"})
		return
	}

	emailAddr := normalizeEmail(req.Email)
	if emailAddr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "邮箱不能为空"})
		return
	}

	var user db.User
	if err := db.DB.Where("email = ?", emailAddr).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "邮箱或密码错误"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "登录失败，请稍后重试"})
		return
	}
	if !user.IsActive {
		c.JSON(http.StatusForbidden, gin.H{"error": "账号已被禁用"})
		return
	}

	// 优先使用验证码登录（若填写了验证码）
	if strings.TrimSpace(req.Code) != "" {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
		defer cancel()
		if err := verifymail.CheckScene(ctx, emailAddr, verifymail.SceneLogin, strings.TrimSpace(req.Code)); err != nil {
			handleVerifyError(c, err)
			return
		}
	} else if req.Password != "" {
		if !user.VerifyPassword(req.Password) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "邮箱或密码错误"})
			return
		}
	} else {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入密码或验证码"})
		return
	}

	issueToken(c, &user)
}

// ==================== 找回密码 ====================

// ResetPassword 通过验证码重置密码
func ResetPassword(c *gin.Context) {
	if !db.GetSettingBool("allow_password_reset", true) {
		c.JSON(http.StatusForbidden, gin.H{"error": "当前未开放找回密码"})
		return
	}

	var req struct {
		Email    string `json:"email"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数不正确"})
		return
	}

	emailAddr := normalizeEmail(req.Email)
	if !isValidEmail(emailAddr) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "邮箱格式不正确"})
		return
	}
	if err := validatePassword(req.Password); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	code := strings.TrimSpace(req.Code)
	if len(code) != 6 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入 6 位验证码"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	if err := verifymail.CheckScene(ctx, emailAddr, verifymail.SceneReset, code); err != nil {
		handleVerifyError(c, err)
		return
	}

	var user db.User
	if err := db.DB.Where("email = ?", emailAddr).First(&user).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "该邮箱未注册"})
		return
	}

	if err := user.SetPassword(req.Password); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重置失败，请稍后重试"})
		return
	}
	if err := db.DB.Model(&db.User{}).Where("id = ?", user.ID).Update("password", user.Password).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重置失败，请稍后重试"})
		return
	}

	log.Printf("用户 %s 已重置密码", user.Email)
	c.JSON(http.StatusOK, gin.H{"message": "密码已重置，请使用新密码登录"})
}

// ==================== 修改密码 ====================

// ChangePassword 登录状态下修改密码
func ChangePassword(c *gin.Context) {
	current := middleware.GetCurrentUser(c)
	if current == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
		Code        string `json:"code"` // 可选：用验证码代替旧密码
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数不正确"})
		return
	}

	if err := validatePassword(req.NewPassword); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var user db.User
	if err := db.DB.First(&user, current.ID).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "用户不存在"})
		return
	}

	// 使用验证码，或校验旧密码
	if strings.TrimSpace(req.Code) != "" {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
		defer cancel()
		if err := verifymail.CheckScene(ctx, user.Email, verifymail.SceneChange, strings.TrimSpace(req.Code)); err != nil {
			handleVerifyError(c, err)
			return
		}
	} else if !user.VerifyPassword(req.OldPassword) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "原密码不正确"})
		return
	}

	if err := user.SetPassword(req.NewPassword); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "修改失败，请稍后重试"})
		return
	}
	if err := db.DB.Model(&db.User{}).Where("id = ?", user.ID).Update("password", user.Password).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "修改失败，请稍后重试"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "密码已更新"})
}

// ==================== 变更邮箱 ====================

// ChangeEmail 变更邮箱（需要新邮箱验证码 + 密码或旧邮箱验证码）
func ChangeEmail(c *gin.Context) {
	current := middleware.GetCurrentUser(c)
	if current == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	var req struct {
		NewEmail string `json:"new_email"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数不正确"})
		return
	}

	newEmail := normalizeEmail(req.NewEmail)
	if !isValidEmail(newEmail) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "新邮箱格式不正确"})
		return
	}

	code := strings.TrimSpace(req.Code)
	if len(code) != 6 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入新邮箱收到的 6 位验证码"})
		return
	}

	var user db.User
	if err := db.DB.First(&user, current.ID).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "用户不存在"})
		return
	}

	if req.Password != "" && !user.VerifyPassword(req.Password) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "密码不正确"})
		return
	}

	if userExists(newEmail) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "该邮箱已被其他账号使用"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	if err := verifymail.CheckScene(ctx, newEmail, verifymail.SceneChange, code); err != nil {
		handleVerifyError(c, err)
		return
	}

	if err := db.DB.Model(&db.User{}).Where("id = ?", user.ID).Update("email", newEmail).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "变更失败，请稍后重试"})
		return
	}

	log.Printf("用户 %s 变更邮箱为 %s", user.Email, newEmail)
	c.JSON(http.StatusOK, gin.H{"message": "邮箱已更新，请重新登录", "email": newEmail})
}

// ==================== 会话 ====================

// CheckAuth 检查登录状态
func CheckAuth(c *gin.Context) {
	current := middleware.GetCurrentUser(c)
	if current == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
		return
	}

	var user db.User
	if err := db.DB.First(&user, current.ID).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "用户不存在"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user": gin.H{
			"id":       user.ID,
			"email":    user.Email,
			"username": user.Username,
			"is_admin": user.IsAdmin,
		},
	})
}

// Logout 退出登录（无状态 JWT）
func Logout(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"message": "已退出登录"})
}

// PublicConfig 未登录可读的前端配置
func PublicConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"allow_registration":   db.GetSettingBool("allow_registration", true),
		"allow_anonymous":      db.GetSettingBool("allow_anonymous_download", true),
		"allow_password_reset": db.GetSettingBool("allow_password_reset", true),
		"verify_register":      db.GetSettingBool("verify_required_register", true),
		"verify_login":         db.GetSettingBool("verify_required_login", false),
		"verify_enabled":       verifymail.Enabled(),
		"max_file_size_mb":     db.GetSettingInt("max_file_size_mb", 2048),
		"queue_enabled":        db.GetSettingBool("queue_enabled", true),
	})
}

// ==================== 内部工具 ====================

func issueToken(c *gin.Context, user *db.User) {
	expiresIn := 7
	if cfg != nil {
		expiresIn = cfg.JWT.ExpiresIn
	}
	token, err := auth.GenerateToken(user.ID, user.Email, expiresIn)
	if err != nil {
		log.Printf("生成令牌失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "登录失败，请稍后重试"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token": token,
		"user": gin.H{
			"id":         user.ID,
			"email":      user.Email,
			"username":   user.Username,
			"is_admin":   user.IsAdmin,
			"created_at": user.CreatedAt,
		},
	})
}

func handleVerifyError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, verifymail.ErrRateLimited):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
	case errors.Is(err, verifymail.ErrNotConfigured):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	case errors.Is(err, verifymail.ErrInvalidCode):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		log.Printf("验证码服务错误: %v", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "验证码服务暂时不可用，请稍后重试"})
	}
}

func normalizeScene(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", verifymail.SceneRegister:
		return verifymail.SceneRegister
	case verifymail.SceneLogin:
		return verifymail.SceneLogin
	case verifymail.SceneReset:
		return verifymail.SceneReset
	case verifymail.SceneChange:
		return verifymail.SceneChange
	}
	return ""
}

func userExists(email string) bool {
	var count int64
	db.DB.Model(&db.User{}).Where("email = ?", email).Count(&count)
	return count > 0
}

func countUsers() int64 {
	var count int64
	db.DB.Model(&db.User{}).Count(&count)
	return count
}

func normalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func isValidEmail(value string) bool {
	if len(value) == 0 || len(value) > 254 {
		return false
	}
	return emailPattern.MatchString(value)
}

func validatePassword(password string) error {
	if len(password) < 8 {
		return errors.New("密码至少 8 位")
	}
	if len(password) > 72 {
		return errors.New("密码不能超过 72 位")
	}
	if !passwordPattern.MatchString(password) {
		return errors.New("密码只能包含可见字符")
	}
	hasLetter, hasDigit := false, false
	for _, r := range password {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			hasLetter = true
		case r >= '0' && r <= '9':
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return errors.New("密码必须同时包含字母和数字")
	}
	return nil
}

func sanitizeUsername(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		}
		if b.Len() >= 32 {
			break
		}
	}
	return b.String()
}

func uniqueUsername(base string) string {
	candidate := base
	for i := 1; i < 100; i++ {
		var count int64
		db.DB.Model(&db.User{}).Where("username = ?", candidate).Count(&count)
		if count == 0 {
			return candidate
		}
		candidate = base + "_" + strconv.Itoa(i)
	}
	return base + "_" + strconv.FormatInt(time.Now().Unix()%100000, 10)
}
