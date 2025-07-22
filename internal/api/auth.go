package api

import (
    "github.com/gin-gonic/gin"
    "github.com/downloader/internal/db"
    "github.com/downloader/internal/email"
    "github.com/downloader/internal/utils"
    "strings"
)

// SendVerificationCode 发送验证码
func SendVerificationCode(c *gin.Context) {
    var req struct {
        Email string `json:"email" binding:"required,email"`
    }

    if err := c.ShouldBindJSON(&req); err != nil {
        c.JSON(400, gin.H{"error": "无效的请求参数"})
        return
    }

    // 发送验证码
    success, message := email.SendVerificationCode(req.Email)
    if !success {
        c.JSON(500, gin.H{"error": message})
        return
    }

    c.JSON(200, gin.H{"message": message})
}

// Register 用户注册
func Register(c *gin.Context) {
    var req struct {
        Email    string `json:"email" binding:"required,email"`
        Password string `json:"password" binding:"required,min=6"`
        Code     string `json:"code" binding:"required,len=6"`
        Username string `json:"username"`
    }

    if err := c.ShouldBindJSON(&req); err != nil {
        c.JSON(400, gin.H{"error": "无效的请求参数"})
        return
    }

    // 验证验证码
    valid, err := db.VerifyCode(req.Email, req.Code)
    if err != nil {
        c.JSON(500, gin.H{"error": "验证码验证失败"})
        return
    }
    if !valid {
        c.JSON(400, gin.H{"error": "验证码无效或已过期"})
        return
    }

    // 检查邮箱是否已注册
    var existingUser db.User
    if err := db.DB.Where("email = ?", req.Email).First(&existingUser).Error; err == nil {
        c.JSON(400, gin.H{"error": "该邮箱已注册"})
        return
    }

    // 如果未提供用户名，则使用邮箱地址的用户名部分
    username := req.Username
    if username == "" {
        username = strings.Split(req.Email, "@")[0]
    }

    // 创建新用户
    user := &db.User{
        Email:    req.Email,
        Username: username,
        Password: utils.HashPassword(req.Password),
    }

    if err := db.DB.Create(user).Error; err != nil {
        c.JSON(500, gin.H{"error": "创建用户失败"})
        return
    }

    c.JSON(200, gin.H{"message": "注册成功"})
}