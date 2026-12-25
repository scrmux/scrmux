package db

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"scrmux/consts"
)

var ErrInvalidStorageKey = errors.New("invalid storage userID or keyName")

// 只允许单级安全文件名：首字符为字母/数字/_/-，后续允许 .，长度 1~128。
// 天然拒绝空值、"."、".."、隐藏文件、路径分隔符 (/ \) 及 NUL 字节。
func validateStorageSegment(s string) error {
	if len(s) == 0 || len(s) > 128 {
		return ErrInvalidStorageKey
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		isAllowedPunct := c == '_' || c == '-' || (c == '.' && i > 0)
		if !isAlphaNum && !isAllowedPunct {
			return ErrInvalidStorageKey
		}
	}
	return nil
}

func SaveUserStorage(userID string, keyName string, data []byte) error {
	if err := validateStorageSegment(userID); err != nil {
		return err
	}
	if err := validateStorageSegment(keyName); err != nil {
		return err
	}

	usersDir := filepath.Join(consts.DATA_DIR, "users")
	if err := os.MkdirAll(usersDir, 0755); err != nil {
		return err
	}

	usersRoot, err := os.OpenRoot(usersDir)
	if err != nil {
		return err
	}
	defer usersRoot.Close()

	if err := usersRoot.Mkdir(userID, 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}

	userRoot, err := usersRoot.OpenRoot(userID)
	if err != nil {
		return err
	}
	defer userRoot.Close()

	f, err := userRoot.OpenFile(keyName, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func LoadUserStorage(userID string, keyName string) ([]byte, error) {
	if err := validateStorageSegment(userID); err != nil {
		return nil, err
	}
	if err := validateStorageSegment(keyName); err != nil {
		return nil, err
	}

	usersDir := filepath.Join(consts.DATA_DIR, "users")
	usersRoot, err := os.OpenRoot(usersDir)
	if err != nil {
		return nil, err
	}
	defer usersRoot.Close()

	userRoot, err := usersRoot.OpenRoot(userID)
	if err != nil {
		return nil, err
	}
	defer userRoot.Close()

	f, err := userRoot.Open(keyName)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return io.ReadAll(f)
}
