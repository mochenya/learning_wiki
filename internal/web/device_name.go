// Package web 提供面向浏览器的 Web API v1、有状态会话鉴权与静态页面托管。
package web

import (
	"os"
	"strings"
	"unicode"
)

// ParseDeviceName 从 User-Agent 提取简洁可读的设备与浏览器名称。
func ParseDeviceName(ua string) string {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return "Unknown Device"
	}
	low := strings.ToLower(ua)

	browser := "Browser"
	switch {
	case strings.Contains(low, "edg/"):
		browser = "Edge"
	case strings.Contains(low, "opr/") || strings.Contains(low, "opera"):
		browser = "Opera"
	case strings.Contains(low, "firefox/"):
		browser = "Firefox"
	case strings.Contains(low, "chrome/") || strings.Contains(low, "crios/"):
		browser = "Chrome"
	case strings.Contains(low, "safari/"):
		browser = "Safari"
	case strings.Contains(low, "curl/"):
		browser = "curl"
	}

	osName := ""
	switch {
	case strings.Contains(low, "iphone"):
		osName = "iPhone"
	case strings.Contains(low, "ipad"):
		osName = "iPad"
	case strings.Contains(low, "android"):
		osName = "Android"
	case strings.Contains(low, "mac os x") || strings.Contains(low, "macintosh"):
		osName = "macOS"
	case strings.Contains(low, "windows"):
		osName = "Windows"
	case strings.Contains(low, "linux"):
		osName = "Linux"
	}

	if osName == "" {
		return browser
	}
	return browser + " · " + osName
}

// CleanDeviceName 规范化用户提交的自定义设备备注，移除控制字符并压缩首尾空白。
func CleanDeviceName(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// LocalDeviceName 为本机回环一次性登录生成带本机主机名的默认设备名称。
func LocalDeviceName(ua string) string {
	base := ParseDeviceName(ua)
	host, err := os.Hostname()
	if err != nil {
		return base
	}
	host = CleanDeviceName(host)
	if host == "" {
		return base
	}
	return base + " · " + host
}
