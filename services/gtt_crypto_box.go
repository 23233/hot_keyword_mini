// Package services gtt_crypto_box.go
package services

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hot_keyword/config"
	"io"
	"os"
	"strings"
)

const gttCookieEncPrefix = "v1:gcm:"

// resolveGTTCookieEncKey 解析 32 字节 AES-256-GCM 密钥（优先环境变量 GTT_COOKIE_ENC_KEY）。
func resolveGTTCookieEncKey() ([]byte, error) {
	raw := strings.TrimSpace(os.Getenv("GTT_COOKIE_ENC_KEY"))
	if raw == "" && config.Cfg != nil {
		raw = strings.TrimSpace(config.Cfg.GTTCookieEncKey)
	}
	if raw == "" {
		return nil, errors.New("未配置 GTT_COOKIE_ENC_KEY 加密密钥")
	}
	// 1. 64 位 Hex 编码（32 字节）
	if len(raw) == 64 {
		if decoded, err := hex.DecodeString(raw); err == nil && len(decoded) == 32 {
			return decoded, nil
		}
	}
	// 2. Base64 编码（32 字节）
	if decoded, err := base64.StdEncoding.DecodeString(raw); err == nil && len(decoded) == 32 {
		return decoded, nil
	}
	// 3. 直接 32 字节密钥，或对其做 SHA-256 派生（要求原文至少 16 字节以保证熵值）
	if len(raw) == 32 {
		return []byte(raw), nil
	}
	if len(raw) < 16 {
		return nil, errors.New("GTT_COOKIE_ENC_KEY 长度至少 16 位")
	}
	sum := sha256.Sum256([]byte(raw))
	return sum[:], nil
}

// EncryptGTTCookie 使用 AES-256-GCM 加密歌手盾网易云 Cookie，输出可安全入库的带版本前缀密文。
func EncryptGTTCookie(plainCookie string) (string, error) {
	trimmed := strings.TrimSpace(plainCookie)
	if trimmed == "" {
		return "", errors.New("Cookie 不能为空")
	}
	key, err := resolveGTTCookieEncKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("初始化 AES 加密器失败: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("初始化 GCM 模式失败: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("生成随机 Nonce 失败: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(trimmed), nil)
	return gttCookieEncPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptGTTCookie 使用 AES-256-GCM 解密托管的歌手盾网易云 Cookie。
func DecryptGTTCookie(cipherText string) (string, error) {
	raw := strings.TrimSpace(cipherText)
	if raw == "" {
		return "", errors.New("Cookie 密文不能为空")
	}
	if !strings.HasPrefix(raw, gttCookieEncPrefix) {
		return "", errors.New("Cookie 密文格式非法或缺少版本前缀")
	}
	key, err := resolveGTTCookieEncKey()
	if err != nil {
		return "", err
	}
	payload, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(raw, gttCookieEncPrefix))
	if err != nil {
		return "", fmt.Errorf("解码 Cookie 密文失败: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("初始化 AES 解密器失败: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("初始化 GCM 解密模式失败: %w", err)
	}
	nonceSize := gcm.NonceSize()
	if len(payload) <= nonceSize {
		return "", errors.New("Cookie 密文长度不足")
	}
	nonce, data := payload[:nonceSize], payload[nonceSize:]
	plain, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return "", fmt.Errorf("解密 Cookie 失败（密钥不匹配或密文损坏）: %w", err)
	}
	return string(plain), nil
}
