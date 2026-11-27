package envloader

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv_ParsesAndRespectsExistingEnv(t *testing.T) {
	tmp := t.TempDir()
	envPath := filepath.Join(tmp, ".env")
	content := `
# Comment line
FOO="hello world"
export BAR='single_quoted'
BAZ=plain_value
OVERRIDE_ME=from_file
`
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("OVERRIDE_ME", "from_shell")
	t.Cleanup(func() {
		_ = os.Unsetenv("FOO")
		_ = os.Unsetenv("BAR")
		_ = os.Unsetenv("BAZ")
	})

	loaded := LoadDotEnv(filepath.Join(tmp, "missing.env"), envPath)
	if loaded != envPath {
		t.Fatalf("expected %s, got %q", envPath, loaded)
	}

	if got := os.Getenv("FOO"); got != "hello world" {
		t.Fatalf("expected FOO='hello world', got %q", got)
	}
	if got := os.Getenv("BAR"); got != "single_quoted" {
		t.Fatalf("expected BAR='single_quoted', got %q", got)
	}
	if got := os.Getenv("BAZ"); got != "plain_value" {
		t.Fatalf("expected BAZ='plain_value', got %q", got)
	}
	if got := os.Getenv("OVERRIDE_ME"); got != "from_shell" {
		t.Fatalf("expected OVERRIDE_ME='from_shell', got %q", got)
	}
}
