package auth

import (
	"errors"
	"time"

	"github.com/downloader/internal/config"
	"github.com/golang-jwt/jwt/v5"
)

// JWTClaims 表示 JWT 声明的结构
type JWTClaims struct {
	ID    uint   `json:"id"`
	Email string `json:"email"`
	jwt.RegisteredClaims
}

var jwtSecret string

// InitJWT 初始化 JWT 配置
func InitJWT(cfg *config.Config) {
	jwtSecret = cfg.JWT.Secret
}

// GenerateToken 生成 JWT token
func GenerateToken(userID uint, email string, expiresIn int) (string, error) {
	nowTime := time.Now()
	expireTime := nowTime.Add(time.Duration(expiresIn) * 24 * time.Hour)

	claims := JWTClaims{
		userID,
		email,
		jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expireTime),
			IssuedAt:  jwt.NewNumericDate(nowTime),
			Subject:   email,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(jwtSecret))
}

// ParseToken 解析并验证 JWT token
func ParseToken(tokenString string) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(jwtSecret), nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*JWTClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("无效的令牌")
} 