package db

import (
	"errors"
	"os"
	"path/filepath"
	"scrmux/consts"
	"testing"
)

func TestUserStoragePathTraversal(t *testing.T) {
	origDir := consts.DATA_DIR
	tmpDir := t.TempDir()
	consts.DATA_DIR = tmpDir
	t.Cleanup(func() { consts.DATA_DIR = origDir })

	secretPath := filepath.Join(tmpDir, "config.yml")
	if err := os.WriteFile(secretPath, []byte("jwt_secret: top-secret"), 0600); err != nil {
		t.Fatal(err)
	}

	// 正常读写
	if err := SaveUserStorage("0", "toolbar_layout", []byte(`{"v":1}`)); err != nil {
		t.Fatalf("expected valid save to succeed, got: %v", err)
	}
	got, err := LoadUserStorage("0", "toolbar_layout")
	if err != nil || string(got) != `{"v":1}` {
		t.Fatalf("unexpected load result: %q, err=%v", string(got), err)
	}

	// 恶意输入必须被拦截
	badCases := [][2]string{
		{"0", "../../config.yml"},
		{"0", "../0/toolbar_layout"},
		{"0", "sub/key"},
		{"0", `sub\key`},
		{"0", "."},
		{"0", ".."},
		{"0", ""},
		{"0", "bad\x00key"},
		{"../..", "config.yml"},
	}

	for _, tc := range badCases {
		if err := SaveUserStorage(tc[0], tc[1], []byte("pwned")); !errors.Is(err, ErrInvalidStorageKey) {
			t.Errorf("SaveUserStorage(%q, %q): want ErrInvalidStorageKey, got %v", tc[0], tc[1], err)
		}
		if _, err := LoadUserStorage(tc[0], tc[1]); !errors.Is(err, ErrInvalidStorageKey) {
			t.Errorf("LoadUserStorage(%q, %q): want ErrInvalidStorageKey, got %v", tc[0], tc[1], err)
		}
	}

	// 确认外部文件未被篡改
	after, err := os.ReadFile(secretPath)
	if err != nil || string(after) != "jwt_secret: top-secret" {
		t.Fatalf("config.yml was modified: %q, err=%v", string(after), err)
	}
}
