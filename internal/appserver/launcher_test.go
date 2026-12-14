package appserver

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLauncher_InvalidFunction_RejectsInput(t *testing.T) {
	for _, name := range []string{"", "-c", "a;true", "wrapper --flag", "/bin/sh"} {
		var launcher Launcher
		if launcher.SetZshFunction(name) == nil {
			t.Fatal("accepted invalid function")
		}
	}
}

func TestLauncher_ZshFunction_ForwardsArgumentsWithoutFallback(t *testing.T) {
	if _, err := os.Stat("/bin/zsh"); os.IsNotExist(err) {
		t.Skip("zsh is unavailable")
	}
	dir := t.TempDir()
	t.Setenv("ZDOTDIR", dir)
	t.Setenv("CODEX_ASYNC_TASKS_CLI", "/bin/true")
	fixture := "test-wrapper() { print -r -- \"$#:$1:$2\"; }\n"
	if err := os.WriteFile(filepath.Join(dir, ".zshenv"), []byte(fixture), 0600); err != nil {
		t.Fatal(err)
	}

	var launcher Launcher
	if err := launcher.SetZshFunction("test-wrapper"); err != nil {
		t.Fatal(err)
	}
	output, err := launcher.NewServer(t.Context()).Output()
	if err != nil || string(output) != "2:app-server:--stdio\n" {
		t.Fatal("wrapper did not receive the expected arguments")
	}
	t.Setenv("ZDOTDIR", t.TempDir())
	if err := launcher.NewServer(t.Context()).Run(); err == nil {
		t.Fatal("missing function allowed execution")
	}
}
