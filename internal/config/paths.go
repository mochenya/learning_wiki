package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

func expand(path string) (string, error) {
	if len(path) < 2 || path[0] != '~' || !os.IsPathSeparator(path[1]) {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, path[2:]), nil
}

// Path 依次采用命令行、LEARNINGWIKI_CONFIG 或系统的用户配置目录。
func Path(custom string) (string, error) {
	if custom == "" {
		custom = os.Getenv("LEARNINGWIKI_CONFIG")
	}
	if custom != "" {
		return expand(custom)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "learningwiki", "config.toml"), nil
}

func databasePath(platform string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	legacy := filepath.Join(data, "learningwiki", "learningwiki.db")
	switch platform {
	case "windows":
		data = os.Getenv("LOCALAPPDATA")
		if !filepath.IsAbs(data) {
			return "", errors.New("LOCALAPPDATA 缺失或无效，请在配置中指定 storage.path")
		}
	case "darwin":
		data = filepath.Join(home, "Library", "Application Support")
	default:
		return legacy, nil
	}

	// 升级时保留原库。旧版 Windows 初始化失败可能留下空文件。
	path := filepath.Join(data, "learningwiki", "learningwiki.db")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		info, err := os.Stat(legacy)
		if err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return legacy, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return path, nil
}

func webStatePath(platform string) (string, error) {
	dbPath, err := databasePath(platform)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(dbPath), "web.db"), nil
}

// WebStatePath 返回独立 Web 运行态数据库路径，默认与学习库同目录。
func (c Config) WebStatePath() (string, error) {
	storage, err := expand(c.Storage.Path)
	if err != nil {
		return "", err
	}
	var path string
	switch {
	case c.Web.StatePath != "":
		path, err = expand(c.Web.StatePath)
	case c.Mode == "local" && c.Storage.Path != "":
		path = filepath.Join(filepath.Dir(storage), "web.db")
	default:
		return webStatePath(runtime.GOOS)
	}
	if err != nil || c.Mode != "local" {
		return path, err
	}
	// 先展开默认路径再比较，防止学习库恰好也叫 web.db。
	state, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	wiki, err := filepath.Abs(storage)
	if err != nil {
		return "", err
	}
	if state == wiki {
		return "", errors.New("web.state_path 不能与 storage.path 相同")
	}
	return path, nil
}
