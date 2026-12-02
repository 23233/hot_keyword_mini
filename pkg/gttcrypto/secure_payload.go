// Package gttcrypto secure_payload.go
package gttcrypto

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const envelopeVersion = 1

// Envelope 定义与歌推推 gtt_bk 字节级兼容的加密信封结构
type Envelope struct {
	// Encrypted 标识当前载荷是否已加密
	Encrypted bool `json:"encrypted"`
	// Version 加密协议版本号，固定为 1
	Version int `json:"version"`
	// Payload 经 XXTEA 加密并使用 Base64 RawURL 编码后的密文字符串
	Payload string `json:"payload"`
}

// payloadWrapper 内部明文包装结构，包含随机 Nonce 与原始业务 JSON 数据
type payloadWrapper struct {
	Nonce string          `json:"nonce"`
	Data  json.RawMessage `json:"data"`
}

// EncryptJSON 将合法的 JSON 明文加密为与 gtt_bk 兼容的加密信封字节流
func EncryptJSON(plain []byte, key string) ([]byte, error) {
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("加密密钥不能为空")
	}
	if !json.Valid(plain) {
		return nil, fmt.Errorf("待加密内容不是合法 JSON")
	}
	nonce, err := randomNonce()
	if err != nil {
		return nil, fmt.Errorf("生成随机 Nonce 失败: %w", err)
	}
	wrapper := payloadWrapper{
		Nonce: nonce,
		Data:  append(json.RawMessage(nil), plain...),
	}
	wrapperBytes, err := json.Marshal(wrapper)
	if err != nil {
		return nil, err
	}
	cipherBytes := xxteaEncrypt(wrapperBytes, []byte(key))
	envelope := Envelope{
		Encrypted: true,
		Version:   envelopeVersion,
		Payload:   base64.RawURLEncoding.EncodeToString(cipherBytes),
	}
	return json.Marshal(envelope)
}

// DecryptJSON 解密加密信封并还原业务 JSON 明文；若输入为合法明文 JSON 则直通兼容返回
func DecryptJSON(input []byte, key string) ([]byte, error) {
	var envelope Envelope
	if err := json.Unmarshal(input, &envelope); err != nil || !envelope.Encrypted || envelope.Payload == "" {
		if json.Valid(input) {
			return input, nil
		}
		return nil, fmt.Errorf("加密 envelope 不是合法 JSON")
	}
	if envelope.Version != envelopeVersion {
		return nil, fmt.Errorf("不支持的加密信封版本: %d", envelope.Version)
	}
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("解密密钥不能为空")
	}
	cipherBytes, err := base64.RawURLEncoding.DecodeString(envelope.Payload)
	if err != nil {
		return nil, err
	}
	plainWrapper, err := xxteaDecrypt(cipherBytes, []byte(key))
	if err != nil {
		return nil, err
	}
	var wrapper payloadWrapper
	if err := json.Unmarshal(plainWrapper, &wrapper); err != nil {
		return nil, err
	}
	if len(wrapper.Data) == 0 {
		return []byte(`{}`), nil
	}
	if !json.Valid(wrapper.Data) {
		return nil, fmt.Errorf("解密后的业务 payload 不是合法 JSON")
	}
	return wrapper.Data, nil
}

// IsEncryptedEnvelope 判断原始字节流是否为合法的加密信封格式
func IsEncryptedEnvelope(raw []byte) bool {
	var envelope Envelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return false
	}
	return envelope.Encrypted && envelope.Payload != ""
}

// randomNonce 生成 12 字节随机 Nonce 并进行 Base64 RawURL 编码
func randomNonce() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// xxteaEncrypt 执行标准 XXTEA 加密算法（含长度尾字）
func xxteaEncrypt(data []byte, key []byte) []byte {
	if len(data) == 0 {
		return data
	}
	v := bytesToUint32(data, true)
	if len(v) < 2 {
		v = append(v, 0)
	}
	k := keyToUint32(key)
	n := len(v) - 1
	var z, y, sum uint32
	const delta uint32 = 0x9E3779B9
	q := 6 + 52/(n+1)
	z = v[n]
	for q > 0 {
		q--
		sum += delta
		e := (sum >> 2) & 3
		for p := 0; p < n; p++ {
			y = v[p+1]
			v[p] += xxteaMX(sum, y, z, uint32(p), e, k)
			z = v[p]
		}
		y = v[0]
		v[n] += xxteaMX(sum, y, z, uint32(n), e, k)
		z = v[n]
	}
	return uint32ToBytes(v, false)
}

// xxteaDecrypt 执行标准 XXTEA 解密算法并按长度尾字截断还原
func xxteaDecrypt(data []byte, key []byte) ([]byte, error) {
	if len(data) < 8 || len(data)%4 != 0 {
		return nil, fmt.Errorf("密文长度非法: %d（必须至少 8 字节且为 4 字节整数倍）", len(data))
	}
	v := bytesToUint32(data, false)
	if len(v) < 2 {
		return nil, errors.New("密文块数不足")
	}
	k := keyToUint32(key)
	n := len(v) - 1
	const delta uint32 = 0x9E3779B9
	q := 6 + 52/(n+1)
	sum := uint32(q) * delta
	y := v[0]
	for sum != 0 {
		e := (sum >> 2) & 3
		for p := n; p > 0; p-- {
			z := v[p-1]
			v[p] -= xxteaMX(sum, y, z, uint32(p), e, k)
			y = v[p]
		}
		z := v[n]
		v[0] -= xxteaMX(sum, y, z, 0, e, k)
		y = v[0]
		sum -= delta
	}
	plain := uint32ToBytes(v, true)
	if plain == nil {
		return nil, errors.New("XXTEA 解密长度校验失败")
	}
	return plain, nil
}

// xxteaMX 计算 XXTEA 轮函数混合值
func xxteaMX(sum, y, z, p, e uint32, k []uint32) uint32 {
	return ((z >> 5) ^ (y << 2)) + ((y >> 3) ^ (z << 4)) ^ ((sum ^ y) + (k[(p&3)^e] ^ z))
}

// keyToUint32 将任意长度密钥补齐或截断为 16 字节并转换为 4 个小端 uint32
func keyToUint32(key []byte) []uint32 {
	fixed := make([]byte, 16)
	copy(fixed, key)
	return bytesToUint32(fixed, false)
}

// bytesToUint32 将字节数组按小端序转换为 uint32 切片
func bytesToUint32(data []byte, includeLength bool) []uint32 {
	n := (len(data) + 3) / 4
	result := make([]uint32, n)
	for i, b := range data {
		result[i>>2] |= uint32(b) << uint((i&3)*8)
	}
	if includeLength {
		result = append(result, uint32(len(data)))
	}
	return result
}

// uint32ToBytes 将 uint32 切片按小端序还原为字节数组
func uint32ToBytes(data []uint32, includeLength bool) []byte {
	if len(data) == 0 {
		return nil
	}
	n := len(data) * 4
	if includeLength {
		m := int(data[len(data)-1])
		if m < 0 || m < n-7 || m > n-4 {
			return nil
		}
		n = m
	}
	result := make([]byte, len(data)*4)
	for i, v := range data {
		binary.LittleEndian.PutUint32(result[i*4:], v)
	}
	return result[:n]
}
