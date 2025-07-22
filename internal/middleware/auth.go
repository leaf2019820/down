package middleware

import (
	"log"
	"strings"

	"github.com/downloader/internal/auth"
	"github.com/downloader/internal/db"
	"github.com/gin-gonic/gin"
)

// CurrentUser 是提取自令牌的用户信息
type CurrentUser struct {
	ID       uint   `json:"id"`
	Email    string `json:"email"`
	Username string `json:"username"`
}

// JWTAuth JWT认证中间件
func JWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 获取Authorization头
		authHeader := c.GetHeader("Authorization")
		
		log.Printf("收到请求: %s %s, 有认证头: %t", c.Request.Method, c.Request.URL.Path, authHeader != "")
		
		if authHeader != "" && strings.HasPrefix(authHeader, "Bearer ") {
			// 提取token
			tokenString := authHeader[7:]
			
			// 解析并验证token
			claims, err := auth.ParseToken(tokenString)
			if err == nil {
				// token有效，用户信息存储到上下文
				user := &db.User{}
				result := db.DB.Where("id = ? AND email = ?", claims.ID, claims.Email).First(user)
				
				if result.Error == nil {
					// 设置用户信息到上下文
					c.Set("user", &CurrentUser{
						ID:       user.ID,
						Email:    user.Email,
						Username: user.Username,
					})
					
					log.Printf("用户已认证: ID=%d, Email=%s", user.ID, user.Email)
				} else {
					log.Printf("用户认证通过但数据库查询失败: %v", result.Error)
				}
			} else {
				log.Printf("令牌验证失败: %v", err)
			}
		}
		
		// 无论认证是否成功，都继续处理请求
		c.Next()
	}
}

// GetCurrentUser 从上下文中获取当前用户信息
func GetCurrentUser(c *gin.Context) *CurrentUser {
	user, exists := c.Get("user")
	if !exists {
		return nil
	}
	
	return user.(*CurrentUser)
} 