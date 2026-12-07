package shareddata

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

// CryptoEnvelope 是 MQTT / WebDAV 等渠道传输加密消息时的统一封装格式。
// V=1, Enc=aes-256-gcm, Data=base64(nonce || ciphertext)
type CryptoEnvelope struct {
	V    int    `json:"v"`
	Enc  string `json:"enc"`
	Data string `json:"data"`
}

// ParseKey 从原始配置字符串解析 32 字节 AES 密钥。
// 支持 hex 和 base64 两种编码；任何格式错误都返回 nil。
func ParseKey(raw string) []byte {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
		return b
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b
	}
	return nil
}

// Seal 用 AES-256-GCM 加密明文，返回 envelope 的 JSON 字节。
func Seal(key []byte, plain []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, errors.New("shareddata: encryption key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, plain, nil)
	env := CryptoEnvelope{V: 1, Enc: "aes-256-gcm", Data: base64.StdEncoding.EncodeToString(append(nonce, ct...))}
	return json.Marshal(env)
}

// Open 尝试解密封装消息。如果不是 envelope 格式或加密方式不匹配，
// 原样返回输入（调用者可能是收到明文消息）。
func Open(key []byte, wrapped []byte) ([]byte, error) {
	var env CryptoEnvelope
	if err := json.Unmarshal(wrapped, &env); err != nil {
		return wrapped, nil // 不是 envelope，可能是明文
	}
	if env.Enc != "aes-256-gcm" {
		return wrapped, nil
	}
	if len(key) != 32 {
		return nil, errors.New("shareddata: encryption key not initialized")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(env.Data)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(raw) < ns {
		return nil, errors.New("shareddata: ciphertext too short")
	}
	nonce, ct := raw[:ns], raw[ns:]
	return gcm.Open(nil, nonce, ct, nil)
}
