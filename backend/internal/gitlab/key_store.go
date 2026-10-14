package gitlab

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// StoredTokenKey keeps the automatically generated key in the application's
// persistent private volume. It is never exposed as an attachment or API field.
// Atomic link publication avoids partial reads across concurrent app processes.
func StoredTokenKey(fileDir string, create bool) (string, error) {
	directory := filepath.Join(fileDir, ".keys")
	path := filepath.Join(directory, "gitlab-token.key")
	read := func() (string, error) {
		info, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return "", errors.New("代码凭据密钥文件权限不正确")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		value := strings.TrimSpace(string(data))
		_, err = TokenKey(value)
		return value, err
	}
	if info, err := os.Lstat(directory); err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0) {
		return "", errors.New("代码凭据存储目录权限不正确")
	}
	key, err := read()
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) || !create {
		return "", errors.New("代码凭据密钥不可用，请恢复原密钥或检查持久存储")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", errors.New("无法保存代码凭据密钥，请检查持久存储写入权限")
	}
	data := make([]byte, 32)
	if _, err := rand.Read(data); err != nil {
		return "", errors.New("无法生成代码凭据密钥")
	}
	temporary, err := os.CreateTemp(directory, ".gitlab-key-*")
	if err != nil {
		return "", errors.New("无法保存代码凭据密钥")
	}
	defer os.Remove(temporary.Name())
	_, writeErr := temporary.WriteString(base64.StdEncoding.EncodeToString(data) + "\n")
	if writeErr == nil {
		writeErr = temporary.Sync()
	}
	closeErr := temporary.Close()
	if writeErr != nil || closeErr != nil {
		return "", errors.New("无法保存代码凭据密钥")
	}
	if err := os.Link(temporary.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
		return "", errors.New("无法保存代码凭据密钥")
	}
	key, err = read()
	if err != nil {
		return "", errors.New("代码凭据密钥无法读取")
	}
	return key, nil
}
