package main

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

// spawn runs the CLI in dir with path as its only environment variable, so a
// test can never reach the real Rex or a real agent.
func spawn(t *testing.T, dir, path string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut strings.Builder
	cmd := exec.Command(binary, args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + path}
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
}

// fakes returns a directory to use as PATH. It holds stand-ins for the three
// providers and a rex that records its arguments and then runs the shell
// commands in then.
func fakes(t *testing.T, then string) string {
	t.Helper()
	dir := t.TempDir()
	scripts := map[string]string{
		"rex":    `printf '%s\0' "$@" >>"$0.args"` + "\n" + then,
		"claude": "", "codex": "", "agy": "",
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// rexArgs returns the arguments the fake rex in path was given, across every
// time it ran.
func rexArgs(t *testing.T, path string) []string {
	t.Helper()
	recorded, err := os.ReadFile(filepath.Join(path, "rex.args"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(recorded), "\x00"), "\x00")
}

func TestLaunchClaude(t *testing.T) {
	const prompt = "fix \"it\";\n$(exit 1) 'now'"
	// macOS temporary directories are behind a symlink. The CLI is given no PWD,
	// so it sees the resolved path.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The real rex prints what it created, which must not reach the caller.
	path := fakes(t, "echo window:1234")

	stdout, stderr, code := spawn(t, dir, path, "claude", prompt, "--session", "My Work")

	var result map[string]string
	want := map[string]string{"status": "launched", "provider": "claude", "title": "claude", "cwd": dir}
	if err = json.Unmarshal([]byte(stdout), &result); code != 0 || stderr != "" || err != nil || !maps.Equal(result, want) {
		t.Errorf("exit %d, stdout %q, stderr %q, want exit 0 and result %v", code, stdout, stderr, want)
	}
	wantArgs := []string{"window", "new", "claude", "--session", "My Work", "--cwd", dir, "--focus=false", "--", "claude", prompt}
	if got := rexArgs(t, path); !slices.Equal(got, wantArgs) {
		t.Errorf("rex got %q, want %q", got, wantArgs)
	}
}

func TestLaunchRexFailure(t *testing.T) {
	path := fakes(t, "echo 'session not found' >&2; exit 1")

	stdout, stderr, code := spawn(t, "", path, "claude", "hi", "--session", "gone")

	if code == 0 || stdout != "" || !strings.Contains(stderr, "session not found") || !strings.Contains(stderr, "rex did not open the tab") {
		t.Errorf("exit %d, stdout %q, stderr %q, want a nonzero exit and Rex's error", code, stdout, stderr)
	}
}

func TestCommandLine(t *testing.T) {
	const unavailable = "is not available yet"
	const needPrompt = "expected an agent and one non-empty prompt"
	const needSession = "--session is required"

	tests := []struct {
		name  string
		args  []string
		error string
	}{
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
			stdout, stderr, code := spawn(t, "", t.TempDir(), test.args...)
			if code == 0 || stdout != "" || !strings.Contains(stderr, test.error) {
				t.Errorf("exit %d, stdout %q, stderr %q, want a nonzero exit and error %q", code, stdout, stderr, test.error)
			}
		})
	}
}
