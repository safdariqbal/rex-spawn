package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// binary is the compiled CLI that every test runs.
var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "rex-spawn")
	if err != nil {
		panic(err)
	}

	binary = filepath.Join(dir, "rex-spawn")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// spawn runs the CLI with an empty PATH and no inherited environment, so a
// test can never reach the real Rex or a real agent.
func spawn(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut strings.Builder
	cmd := exec.Command(binary, args...)
	cmd.Env = []string{"PATH=" + t.TempDir()}
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
}

func TestCommandLine(t *testing.T) {
	const unavailable = "launching is not available yet"
	const needPrompt = "expected an agent and one non-empty prompt"
	const needSession = "--session is required"

	tests := []struct {
		name  string
		args  []string
		error string
	}{
		{"claude", []string{"claude", "hi", "--session", "work"}, unavailable},
		{"codex", []string{"codex", "--session=work", "hi"}, unavailable},
		{"agy with every option", []string{"agy", "--session", "work", "--title", "t", "--model", "m", "--reasoning", "high", "--cwd", ".", "hi"}, unavailable},

		{"no arguments", nil, needPrompt},
		{"missing prompt", []string{"claude", "--session", "work"}, needPrompt},
		{"empty prompt", []string{"claude", "", "--session", "work"}, needPrompt},
		{"unquoted prompt", []string{"claude", "fix", "it", "--session", "work"}, needPrompt},
		{"option after --", []string{"claude", "--session", "work", "--", "hi", "--session", "other"}, needPrompt},
		{"unsupported agent", []string{"gemini", "hi", "--session", "work"}, `unsupported agent "gemini": use claude, codex, or agy`},
		{"unknown option", []string{"claude", "--yolo", "hi", "--session", "work"}, "not defined: -yolo"},
		{"option without value", []string{"claude", "hi", "--session"}, "needs an argument: -session"},
		{"missing session", []string{"claude", "hi"}, needSession},
		{"empty session", []string{"claude", "hi", "--session="}, needSession},
		{"blank session", []string{"claude", "hi", "--session", " \t\n"}, needSession},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stdout, stderr, code := spawn(t, test.args...)
			if code == 0 || stdout != "" || !strings.Contains(stderr, test.error) {
				t.Errorf("exit %d, stdout %q, stderr %q, want a nonzero exit and error %q", code, stdout, stderr, test.error)
			}
		})
	}
}
