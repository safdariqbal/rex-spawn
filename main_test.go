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
	return spawnEnv(t, dir, []string{"PATH=" + path}, args...)
}

// spawnEnv is spawn for a test that controls the whole environment.
func spawnEnv(t *testing.T, dir string, env []string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut strings.Builder
	cmd := exec.Command(binary, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
}

// fakes returns a directory to use as PATH. It holds stand-ins for the three
// providers and a rex that records its launch arguments and then runs the shell
// commands in then. Without any, rex reports the window it made. Anything other
// than a launch goes to rex-query, which says the caller is in session:caller.
func fakes(t *testing.T, then string) string {
	t.Helper()
	if then == "" {
		then = `echo '{"window_id":"window:1234"}'`
	}
	dir := t.TempDir()
	scripts := map[string]string{
		"rex":       `[ "$1" = window ] || exec "$0-query" "$@"` + "\n" + `printf '%s\0' "$@" >>"$0.args"` + "\n" + then,
		"rex-query": `echo '{"session_id":"session:caller"}'`,
		"claude":    "", "codex": "", "agy": "",
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// rexArgs returns the launch arguments the fake rex in path was given, across
// every launch.
func rexArgs(t *testing.T, path string) []string {
	t.Helper()
	recorded, err := os.ReadFile(filepath.Join(path, "rex.args"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(recorded), "\x00"), "\x00")
}

func TestLaunch(t *testing.T) {
	// macOS temporary directories are behind a symlink. The CLI is given no PWD,
	// so it sees the resolved path.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// The first is an option of every program involved. The second looks like one
	// and is full of shell syntax. The others are a bare -- and the name of a
	// subcommand.
	for _, prompt := range []string{"--help", "--", "--help \"it's\" `id`;\n$(exit 1) | é 🚀 \\n *\n", "help"} {
		for _, command := range [][]string{
			{"claude", "--", prompt},
			{"codex", "--", prompt},
			{"agy", "--prompt-interactive=" + prompt},
		} {
			agent := command[0]
			t.Run(agent, func(t *testing.T) {
				// The real rex prints what it created, which must not reach the caller.
				path := fakes(t, "")

				stdout, stderr, code := spawn(t, dir, path, "--session=My Work", "--agent", agent, "--", prompt)

				var result map[string]string
				want := map[string]string{"status": "launched", "provider": agent, "title": agent, "cwd": dir}
				err := json.Unmarshal([]byte(stdout), &result)
				if code != 0 || stderr != "" || err != nil || !maps.Equal(result, want) {
					t.Errorf("exit %d, stdout %q, stderr %q, want exit 0 and result %v", code, stdout, stderr, want)
				}
				wantArgs := append([]string{"window", "new", agent, "--session", "My Work", "--cwd", dir, "--focus=false", "--json", "--"}, command...)
				if got := rexArgs(t, path); !slices.Equal(got, wantArgs) {
					t.Errorf("rex got %q, want %q", got, wantArgs)
				}
			})
		}
	}
}

func TestModelAndReasoning(t *testing.T) {
	tests := []struct {
		name    string
		options []string
		command []string
	}{
		{
			"claude", []string{"--model", "opus", "--reasoning", "high"},
			[]string{"claude", "--model=opus", "--effort=high", "--", "hi"},
		},
		{
			"codex", []string{"--model", "astra", "--reasoning", "high"},
			[]string{"codex", "--model=astra", "-c", `model_reasoning_effort="high"`, "--", "hi"},
		},
		{
			"agy", []string{"--model", "Gemini Pro", "--reasoning", "high"},
			[]string{"agy", "--model=Gemini Pro", "--effort=high", "--prompt-interactive=hi"},
		},
		{
			"codex value that looks like a boolean", []string{"--reasoning", "true"},
			[]string{"codex", "-c", `model_reasoning_effort="true"`, "--", "hi"},
		},
		{
			"codex value that needs escaping", []string{"--reasoning", "\"a\"\nb\x7f"},
			[]string{"codex", "-c", `model_reasoning_effort="\"a\"\nb\u007f"`, "--", "hi"},
		},
		{
			"values starting with a dash", []string{"--model", "-m", "--reasoning", "-r"},
			[]string{"claude", "--model=-m", "--effort=-r", "--", "hi"},
		},
		{
			"empty values", []string{"--model=", "--reasoning="},
			[]string{"codex", "--", "hi"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := fakes(t, "")

			_, stderr, code := spawn(t, "", path, append(test.options, "--session", "work", "--agent", test.command[0], "hi")...)

			if code != 0 {
				t.Fatalf("exit %d, stderr %q, want exit 0", code, stderr)
			}
			got := rexArgs(t, path)
			if got = got[slices.Index(got, "--")+1:]; !slices.Equal(got, test.command) {
				t.Errorf("tab command %q, want %q", got, test.command)
			}
		})
	}
}

// Each launch must also keep its own inputs when they run in parallel.
func TestLaunchTitleAndDirectory(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	caller, sibling := filepath.Join(root, "caller"), filepath.Join(root, "sibling")
	for _, dir := range []string{caller, sibling} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name                    string
		options                 []string
		label, title, directory string
	}{
		{"title and relative directory", []string{"--title", "Review auth", "--cwd", "../sibling"}, "claude: Review auth", "Review auth", sibling},
		{"dash title and absolute directory", []string{"--title=--focus", "--cwd", root}, "claude: --focus", "--focus", root},
		{"empty title", []string{"--title="}, "claude", "claude", caller},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			path := fakes(t, "")
			args := append(test.options, "--session", "for "+test.name, "--agent", "claude", test.name)

			stdout, stderr, code := spawn(t, caller, path, args...)

			var result map[string]string
			want := map[string]string{"status": "launched", "provider": "claude", "title": test.title, "cwd": test.directory}
			if err := json.Unmarshal([]byte(stdout), &result); code != 0 || err != nil || !maps.Equal(result, want) {
				t.Errorf("exit %d, stdout %q, stderr %q, want exit 0 and result %v", code, stdout, stderr, want)
			}
			wantArgs := []string{"window", "new", test.label, "--session", "for " + test.name, "--cwd", test.directory, "--focus=false", "--json", "--", "claude", "--", test.name}
			if got := rexArgs(t, path); !slices.Equal(got, wantArgs) {
				t.Errorf("rex got %q, want %q", got, wantArgs)
			}
		})
	}
}

func TestLaunchBadDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"", file, file + "-missing/.."} {
		path := fakes(t, "")

		stdout, stderr, code := spawn(t, "", path, "--session", "work", "--cwd", dir, "--agent", "claude", "hi")

		if code == 0 || stdout != "" || !strings.Contains(stderr, "cannot use --cwd") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q, want a nonzero exit and a --cwd error", dir, code, stdout, stderr)
		}
		if _, err := os.Stat(filepath.Join(path, "rex.args")); !os.IsNotExist(err) {
			t.Errorf("%q: rex was asked for a tab", dir)
		}
	}
}

func TestLaunchRexFailure(t *testing.T) {
	const refused = "rex did not open the tab"
	const unsure = "the tab may or may not be open"

	tests := []struct {
		name, rex, cause, verdict string
	}{
		{"unknown session", `echo 'session target "work" not found' >&2; exit 3`, "not found", refused},
		{"duplicate label", `echo 'session target "work" is ambiguous' >&2; exit 3`, "is ambiguous", refused},
		{"timeout", "echo 'timed out' >&2; exit 4", "timed out", unsure},
		{"response is not JSON", "echo window:1234", "unexpected response", unsure},
		{"response names no window", "echo '{}'", "unexpected response", unsure},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := fakes(t, test.rex)

			stdout, stderr, code := spawn(t, "", path, "--session", "work", "--agent", "claude", "hi")

			if code == 0 || stdout != "" || !strings.Contains(stderr, test.cause) || !strings.Contains(stderr, test.verdict) {
				t.Errorf("exit %d, stdout %q, stderr %q, want a nonzero exit, %q and %q", code, stdout, stderr, test.cause, test.verdict)
			}
			// A second attempt would be recorded after the first.
			if got := rexArgs(t, path); slices.Index(got, "hi") != len(got)-1 {
				t.Errorf("rex got %q, want one launch request", got)
			}
		})
	}
}

func TestLaunchMissingExecutable(t *testing.T) {
	for _, name := range []string{"rex", "claude", "codex", "agy"} {
		t.Run(name, func(t *testing.T) {
			path := fakes(t, "")
			if err := os.Remove(filepath.Join(path, name)); err != nil {
				t.Fatal(err)
			}

			agent := name
			if name == "rex" {
				agent = "claude"
			}

			stdout, stderr, code := spawn(t, "", path, "--session", "work", "--agent", agent, "hi")

			want := `nothing was launched: exec: "` + name + `": executable file not found`
			if code == 0 || stdout != "" || !strings.Contains(stderr, want) {
				t.Errorf("exit %d, stdout %q, stderr %q, want a nonzero exit and error %q", code, stdout, stderr, want)
			}
			if _, err := os.Stat(filepath.Join(path, "rex.args")); !os.IsNotExist(err) {
				t.Errorf("rex was run: %v", err)
			}
		})
	}
}

func TestCommandLine(t *testing.T) {
	const needPrompt = "expected one non-empty prompt"
	const needAgent = "--agent must be claude, codex, or agy"

	tests := []struct {
		name  string
		args  []string
		error string
	}{
		{"no arguments", nil, needAgent},
		{"missing prompt", []string{"--session", "work", "--agent", "claude"}, needPrompt},
		{"empty prompt", []string{"--session", "work", "--agent", "claude", ""}, needPrompt},
		{"unquoted prompt", []string{"--session", "work", "--agent", "claude", "fix", "it"}, needPrompt},
		{"option after prompt", []string{"--session", "work", "--agent", "claude", "hi", "--title=review"}, needPrompt},
		{"missing agent", []string{"--session", "work", "hi"}, needAgent},
		{"unsupported agent", []string{"--session", "work", "--agent", "gemini", "hi"}, needAgent},
		{"unknown option", []string{"--session", "work", "--yolo", "--agent", "claude", "hi"}, "not defined: -yolo"},
		{"option without value", []string{"--session"}, "needs an argument: -session"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stdout, stderr, code := spawn(t, "", t.TempDir(), test.args...)
			if code != 2 || stdout != "" || strings.Count(stderr, test.error) != 1 || strings.Count(stderr, "usage: rex-spawn") != 1 {
				t.Errorf("exit %d, stdout %q, stderr %q, want exit 2, with error %q and the usage once each", code, stdout, stderr, test.error)
			}
		})
	}
}

func TestHelp(t *testing.T) {
	stdout, stderr, code := spawn(t, "", t.TempDir(), "-h")
	if code != 0 || stdout != "" || !strings.HasPrefix(stderr, "usage: rex-spawn") {
		t.Errorf("exit %d, stdout %q, stderr %q, want exit 0 and only the usage", code, stdout, stderr)
	}
}
