package auth

import (
	"net/http"
	"strings"

	"github.com/downloader/internal/auth"
	"github.com/downloader/internal/config"
	"github.com/downloader/internal/db"
	"github.com/downloader/internal/email"
	"github.com/downloader/internal/middleware"
	"github.com/gin-gonic/gin"
)

var cfg *config.Config

// InitAuthAPI 初始化认证API
func InitAuthAPI(config *config.Config) {
	cfg = config
}

// SendVerificationCode 发送验证码
func SendVerificationCode(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "邮箱不能为空",
		})
		return
	}
	
	// 验证邮箱格式
	if !isValidEmail(req.Email) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "邮箱格式不正确",
		})
		return
	}
	
	// 检查邮箱是否已注册
	var count int64
	db.DB.Model(&db.User{}).Where("email = ?", req.Email).Count(&count)
	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "该邮箱已注册",
		})
		return
	}
	
	// 发送验证码
	success, message := email.SendVerificationCode(req.Email)
	if success {
		c.JSON(http.StatusOK, gin.H{
			"message": message,
		})
	} else {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": message,
		})
	}
}

// Register 用户注册
func Register(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required"`
		Code     string `json:"code" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "所有字段都不能为空",
		})
		return
	}
	
	// 验证邮箱格式
	if !isValidEmail(req.Email) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "邮箱格式不正确",
		})
		return
	}
	
	// 验证密码格式
	if !isValidPassword(req.Password) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "密码必须至少6位，且包含字母和数字",
		})
		return
	}
	
	// 验证验证码
	success, message := email.VerifyCode(req.Email, req.Code)
	if !success {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": message,
		})
		return
	}
	
	// 检查邮箱是否已注册
	var count int64
	db.DB.Model(&db.User{}).Where("email = ?", req.Email).Count(&count)
	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "该邮箱已注册",
		})
		return
	}
	
	// 生成用户名（使用邮箱前缀）
	username := strings.Split(req.Email, "@")[0]
	
	// 创建新用户
	user := &db.User{
		Email:    req.Email,
		Username: username,
	}
	
	if err := user.SetPassword(req.Password); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "注册失败，请稍后重试",
		})
		return
	}
	
	if err := db.DB.Create(user).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "注册失败，请稍后重试",
		})
		return
	}
	
	c.JSON(http.StatusOK, gin.H{
		"message": "注册成功",
	})
}

// Login 用户登录
func Login(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "邮箱和密码不能为空",
		})
		return
	}
	
	// 查找用户
	var user db.User
	if err := db.DB.Where("email = ?", req.Email).First(&user).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "用户不存在",
		})
		return
	}
	
	// 验证密码
	if !user.VerifyPassword(req.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "密码错误",
		})
		return
	}
	
	// 生成JWT token
	token, err := auth.GenerateToken(user.ID, user.Email, cfg.JWT.ExpiresIn)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "登录失败，请稍后重试",
		})
		return
	}
	
	c.JSON(http.StatusOK, gin.H{
		"token": token,
		"user": gin.H{
			"id":        user.ID,
			"email":     user.Email,
			"createdAt": user.CreatedAt,
		},
	})
}

// CheckAuth 检查登录状态
func CheckAuth(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "未登录",
		})
		return
	}
	
	var dbUser db.User
	if err := db.DB.First(&dbUser, user.ID).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "用户不存在",
		})
		return
	}
	
	c.JSON(http.StatusOK, gin.H{
		"user": gin.H{
			"id":    dbUser.ID,
			"email": dbUser.Email,
		},
	})
}

// 验证邮箱格式
func isValidEmail(email string) bool {
	return strings.Contains(email, "@") && strings.Contains(email, ".")
}

// 验证密码格式
func isValidPassword(password string) bool {
	if len(password) < 6 {
		return false
	}
	
	hasLetter := false
	hasNumber := false
	
	for _, char := range password {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') {
			hasLetter = true
		} else if char >= '0' && char <= '9' {
			hasNumber = true
		}
		
		if hasLetter && hasNumber {
			return true
		}
	}
	
	return false
} 