package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
)

const defaultTokenEnv = "LEARNINGWIKI_TOKEN"

// TokenEnv 仅在使用凭据时补齐默认环境变量，避免保存配置时把隐式来源变为必填项。
func (c Config) TokenEnv() string {
	if c.Auth.Env == "" && c.Auth.File == "" {
		return defaultTokenEnv
	}
	return c.Auth.Env
}

// OptionalToken 在纯 OAuth 模式下允许省略默认静态 Token，显式来源仍必须有效。
func (c Config) OptionalToken() (string, error) {
	optional := c.Auth.OAuth.Enabled && c.Auth.Env == "" && c.Auth.File == ""
	return c.readToken(optional)
}

// Token 按需读取非空凭据，拒绝其他用户可访问的文件。
func (c Config) Token() (string, error) {
	return c.readToken(false)
}

func (c Config) readToken(optional bool) (string, error) {
	value := os.Getenv(c.TokenEnv())
	if optional && value == "" {
		return "", nil
	}
	if c.Auth.File != "" {
		if runtime.GOOS == "windows" {
			return "", errors.New("当前 Windows 暂不支持 token_file，请使用 token_env 指定凭据环境变量")
		}
		f, err := os.Open(c.Auth.File)
		if err != nil {
			return "", err
		}
		defer func() { _ = f.Close() }()
		info, err := f.Stat()
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return "", errors.New("凭据需使用仅本人可读的普通文件")
		}
		b, err := io.ReadAll(f)
		if err != nil {
			return "", err
		}
		value = strings.TrimSpace(string(b))
	}
	if value == "" || strings.ContainsAny(value, " \t\r\n") {
		return "", errors.New("缺少有效的 Learning Wiki Token")
	}
	return value, nil
}

// Generate 生成独立的随机凭据，不修改现有配置。
func Generate() string {
	var buf [32]byte
	rand.Read(buf[:])
	return "lw_" + base64.RawURLEncoding.EncodeToString(buf[:])
}
