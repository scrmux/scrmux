package audio

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed rk-enc-native/rk-opus-enc
var nativeOpusEncoder []byte

func releaseNativeOpusEncoder() (string, error) {
	if len(nativeOpusEncoder) == 0 {
		return "", fmt.Errorf("embedded rk-opus-enc is empty")
	}
	path := filepath.Join(os.TempDir(), "rk-opus-enc")

	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, nativeOpusEncoder) {
		_ = os.Chmod(path, 0755)
		return path, nil
	}

	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	if err := os.WriteFile(tmp, nativeOpusEncoder, 0755); err != nil {
		return "", fmt.Errorf("write native opus encoder: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("install native opus encoder: %w", err)
	}
	return path, nil
}
