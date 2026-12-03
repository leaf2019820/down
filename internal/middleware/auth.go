package middleware

import (
	"log"
	"net/http"
	"strings"

	"github.com/downloader/internal/auth"
	"github.com/downloader/internal/db"
	"github.com/gin-gonic/gin"
)

// ContextUserKey 用户信息在上下文中的键
const ContextUserKey = "user"

// CurrentUser 提取自令牌的用户信息
type CurrentUser struct {
	ID       uint   `json:"id"`
	Email    string `json:"email"`
	Username string `json:"username"`
	IsAdmin  bool   `json:"is_admin"`
}

// JWTAuth 解析可选 Bearer Token（不拦截请求）
func JWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 支持 API Key（供开放 API/WebDAV 使用）
		if key := c.GetHeader("X-API-Key"); key != "" {
			if user := userByAPIKey(key); user != nil {
				c.Set(ContextUserKey, user)
			}
			c.Next()
			return
		}

		authHeader := c.GetHeader("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			// WebDAV / 开放 API 也允许 Basic 认证中的 API Key
			if username, password, ok := c.Request.BasicAuth(); ok && password != "" {
				if user := userByAPIKey(password); user != nil {
					c.Set(ContextUserKey, user)
				} else if username != "" && password != "" {
					if user := userByPassword(username, password); user != nil {
						c.Set(ContextUserKey, user)
					}
				}
			}
			c.Next()
			return
		}

		tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		claims, err := auth.ParseToken(tokenString)
		if err != nil {
			c.Next()
			return
		}

		var user db.User
		if err := db.DB.Where("id = ? AND email = ?", claims.ID, claims.Email).First(&user).Error; err != nil {
			c.Next()
			return
		}
		if !user.IsActive {
			c.Next()
			return
		}

		c.Set(ContextUserKey, &CurrentUser{
			ID:       user.ID,
			Email:    user.Email,
			Username: user.Username,
			IsAdmin:  user.IsAdmin,
		})
		c.Next()
	}
}

// userByAPIKey 通过 API Key 查找用户
func userByAPIKey(rawKey string) *CurrentUser {
	hash := auth.HashAPIKey(rawKey)
	var key db.APIKey
	if err := db.DB.Where("key_hash = ? AND revoked = ?", hash, false).First(&key).Error; err != nil {
		return nil
	}
	var user db.User
	if err := db.DB.First(&user, key.UserID).Error; err != nil || !user.IsActive {
		return nil
	}
	log.Printf("API Key 认证成功: user=%s key=%s", user.Email, key.Prefix)
	return &CurrentUser{ID: user.ID, Email: user.Email, Username: user.Username, IsAdmin: user.IsAdmin}
}

// userByPassword 通过用户名/邮箱 + 密码认证（WebDAV 等场景）
func userByPassword(login, password string) *CurrentUser {
	var user db.User
	if err := db.DB.Where("email = ? OR username = ?", strings.ToLower(login), login).First(&user).Error; err != nil {
		return nil
	}
	if !user.IsActive || !user.VerifyPassword(password) {
		return nil
	}
	return &CurrentUser{ID: user.ID, Email: user.Email, Username: user.Username, IsAdmin: user.IsAdmin}
}

// RequireAuth 强制登录
func RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if GetCurrentUser(c) == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
			return
		}
		c.Next()
	}
}

// RequireAdmin 强制管理员
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := GetCurrentUser(c)
		if user == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
			return
		}
		if !user.IsAdmin {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "需要管理员权限"})
			return
		}
		c.Next()
	}
}

// GetCurrentUser 读取上下文用户
func GetCurrentUser(c *gin.Context) *CurrentUser {
	value, exists := c.Get(ContextUserKey)
	if !exists {
		return nil
	}
	user, ok := value.(*CurrentUser)
	if !ok {
		return nil
	}
	return user
}
