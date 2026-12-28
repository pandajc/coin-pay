package secret

import (
	"os"
	"path/filepath"
	"testing"
)

// .env 解析规则：注释/空行跳过、引号剥除、export 前缀、已存在的环境变量不覆盖、缺失文件静默
func TestLoadDotEnv(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".env")
	content := `# 注释行
PLAIN=hello
QUOTED="with space"
SINGLE='sq'
export EXPORTED=1
=empty-key-skip

ALREADY_SET=from-file
`
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	t.Setenv("ALREADY_SET", "from-env") // 预置：文件不得覆盖

	LoadDotEnv(p)
	for k, want := range map[string]string{
		"PLAIN":       "hello",
		"QUOTED":      "with space",
		"SINGLE":      "sq",
		"EXPORTED":    "1",
		"ALREADY_SET": "from-env",
	} {
		if got := os.Getenv(k); got != want {
			t.Fatalf("%s=%q, want %q", k, got, want)
		}
	}

	LoadDotEnv(filepath.Join(dir, "not-exists")) // 缺失文件静默
	if os.Getenv("PLAIN") != "hello" {
		t.Fatal("缺失文件应无副作用")
	}
}
