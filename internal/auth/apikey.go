package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// HashAPIKey 计算 API Key 的存储哈希
func HashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

// GenerateAPIKey 生成新的 API Key，返回明文与展示前缀
func GenerateAPIKey() (string, string, error) {
	token, err := randomToken(24)
	if err != nil {
		return "", "", err
	}
	raw := "dsk_" + token
	prefix := raw[:12]
	return raw, prefix, nil
}
