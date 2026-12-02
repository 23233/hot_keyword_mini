// Package gttcrypto secure_payload_test.go
package gttcrypto

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestEncryptDecryptRoundTrip 验证中文字符、嵌套对象与空对象的加解密一致性
func TestEncryptDecryptRoundTrip(t *testing.T) {
	const testKey = "gtt-secret-key-2026"

	cases := []struct {
		name  string
		plain string
	}{
		{
			name:  "中文字符载荷",
			plain: `{"title":"歌推推热门关键词","desc":"测试中文与表情🎵","tags":["抖音","快手","热歌"]}`,
		},
		{
			name:  "深层嵌套对象",
			plain: `{"user":{"id":10086,"profile":{"nickname":"音乐人小王","vip":true,"stats":{"play":123456,"like":9876}}},"list":[{"k":"a","v":1},{"k":"b","v":null}]}`,
		},
		{
			name:  "空对象",
			plain: `{}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encrypted, err := EncryptJSON([]byte(tc.plain), testKey)
			if err != nil {
				t.Fatalf("加密失败: %v", err)
			}
			if !IsEncryptedEnvelope(encrypted) {
				t.Fatalf("加密结果应被识别为加密信封: %s", string(encrypted))
			}

			var env Envelope
			if err := json.Unmarshal(encrypted, &env); err != nil {
				t.Fatalf("解析信封失败: %v", err)
			}
			if !env.Encrypted || env.Version != 1 || env.Payload == "" {
				t.Fatalf("信封字段异常: %+v", env)
			}

			decrypted, err := DecryptJSON(encrypted, testKey)
			if err != nil {
				t.Fatalf("解密失败: %v", err)
			}

			var wantObj, gotObj interface{}
			if err := json.Unmarshal([]byte(tc.plain), &wantObj); err != nil {
				t.Fatalf("反序列化期望 JSON 失败: %v", err)
			}
			if err := json.Unmarshal(decrypted, &gotObj); err != nil {
				t.Fatalf("反序列化解密 JSON 失败: %v", err)
			}
			if !reflect.DeepEqual(wantObj, gotObj) {
				t.Fatalf("解密结果不一致\nwant: %s\ngot:  %s", tc.plain, string(decrypted))
			}
		})
	}
}

// TestPlaintextPassthrough 验证明文 JSON 直通兼容
func TestPlaintextPassthrough(t *testing.T) {
	plain := []byte(`{"code":0,"msg":"ok","data":{"name":"直通测试"}}`)
	if IsEncryptedEnvelope(plain) {
		t.Fatalf("明文 JSON 不应被识别为加密信封")
	}

	out, err := DecryptJSON(plain, "any-key")
	if err != nil {
		t.Fatalf("明文直通解密失败: %v", err)
	}
	if string(out) != string(plain) {
		t.Fatalf("明文直通内容不一致: got=%s want=%s", string(out), string(plain))
	}
}

// TestCorruptedCipherAndErrors 验证损坏密文、错误密钥及非法 JSON 报错
func TestCorruptedCipherAndErrors(t *testing.T) {
	const testKey = "gtt-secret-key-2026"

	t.Run("加密非法JSON应报错", func(t *testing.T) {
		if _, err := EncryptJSON([]byte(`{invalid-json`), testKey); err == nil {
			t.Fatalf("预期加密非法 JSON 返回错误，实际为 nil")
		}
	})

	t.Run("损坏的Base64密文应报错", func(t *testing.T) {
		badEnv := []byte(`{"encrypted":true,"version":1,"payload":"!!!not-valid-base64!!!"}`)
		if !IsEncryptedEnvelope(badEnv) {
			t.Fatalf("预期识别为信封结构")
		}
		if _, err := DecryptJSON(badEnv, testKey); err == nil {
			t.Fatalf("预期损坏密文解密报错，实际为 nil")
		}
	})

	t.Run("篡改密文字节应报错", func(t *testing.T) {
		encrypted, err := EncryptJSON([]byte(`{"hello":"world"}`), testKey)
		if err != nil {
			t.Fatalf("加密失败: %v", err)
		}
		var env Envelope
		_ = json.Unmarshal(encrypted, &env)
		// 篡改密文头部字符
		if env.Payload[0] == 'A' {
			env.Payload = "B" + env.Payload[1:]
		} else {
			env.Payload = "A" + env.Payload[1:]
		}
		tampered, _ := json.Marshal(env)
		if _, err := DecryptJSON(tampered, testKey); err == nil {
			t.Fatalf("预期篡改密文解密报错，实际为 nil")
		}
	})

	t.Run("错误密钥解密应报错", func(t *testing.T) {
		encrypted, err := EncryptJSON([]byte(`{"secret":123}`), testKey)
		if err != nil {
			t.Fatalf("加密失败: %v", err)
		}
		if _, err := DecryptJSON(encrypted, "wrong-key"); err == nil {
			t.Fatalf("预期错误密钥解密报错，实际为 nil")
		}
	})

	t.Run("非JSON损坏输入应报错", func(t *testing.T) {
		if _, err := DecryptJSON([]byte(`not a json at all`), testKey); err == nil {
			t.Fatalf("预期非 JSON 输入报错，实际为 nil")
		}
	})
}
