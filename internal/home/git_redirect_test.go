package home

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitRedirectsPointGitDepsAtTheBundle(t *testing.T) {
	root := t.TempDir()
	t.Setenv("IMM_STACK_HOME", root)
	git := filepath.Join(root, "mix_deps", "imm_queue", ".git")
	_ = os.MkdirAll(git, 0o755)
	_ = os.MkdirAll(filepath.Join(root, "mix_deps", "jason"), 0o755)
	cfg := "[core]\n\tbare = false\n[remote \"origin\"]\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n\turl = https://github.com/Macioa/imm_queue.git\n"
	_ = os.WriteFile(filepath.Join(git, "config"), []byte(cfg), 0o644)
	got := strings.Join(gitRedirects(), "\n")
	want := "GIT_CONFIG_KEY_0=url." + filepath.ToSlash(filepath.Join(root, "mix_deps", "imm_queue")) + ".insteadOf\nGIT_CONFIG_VALUE_0=https://github.com/Macioa/imm_queue.git\nGIT_CONFIG_COUNT=1"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}
