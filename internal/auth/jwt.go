package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/downloader/internal/config"
	"github.com/golang-jwt/jwt/v5"
)

// JWTClaims JWT 声明
type JWTClaims struct {
	ID    uint   `json:"id"`
	Email string `json:"email"`
	jwt.RegisteredClaims
}

var (
	jwtSecret   string
	maxTokenAge time.Duration
	// ErrInvalidToken 令牌无效
	ErrInvalidToken = errors.New("无效的令牌")
)

// InitJWT 初始化
func InitJWT(cfg *config.Config) {
	jwtSecret = cfg.JWT.Secret
	if cfg.Security.TokenMaxAgeMinutes > 0 {
		maxTokenAge = time.Duration(cfg.Security.TokenMaxAgeMinutes) * time.Minute
	}
}

// GenerateToken 生成令牌
func GenerateToken(userID uint, email string, expiresIn int) (string, error) {
	if expiresIn <= 0 {
		expiresIn = 7
	}
	now := time.Now()
	claims := JWTClaims{
		ID:    userID,
		Email: email,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(expiresIn) * 24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now.Add(-time.Minute)),
			Subject:   email,
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(jwtSecret))
}

// ParseToken 解析并校验令牌
func ParseToken(tokenString string) (*JWTClaims, error) {
	if strings.TrimSpace(tokenString) == "" {
		return nil, ErrInvalidToken
	}
	if jwtSecret == "" {
		return nil, errors.New("JWT 密钥未初始化")
	}

	token, err := jwt.ParseWithClaims(
		tokenString,
		&JWTClaims{},
		func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, ErrInvalidToken
			}
			return []byte(jwtSecret), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok || !token.Valid || claims.ID == 0 {
		return nil, ErrInvalidToken
	}
	if claims.IssuedAt != nil && maxTokenAge > 0 {
		if time.Since(claims.IssuedAt.Time) > maxTokenAge {
			return nil, ErrInvalidToken
		}
	}
	return claims, nil
}

func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
