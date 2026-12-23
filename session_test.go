package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const unidentified = "nothing was launched: cannot identify the caller's Rex session\n"

// detect launches claude without naming a session. The fake rex answers every
// lookup by running the shell commands in query. detect returns the session the
// tab was requested in, which is empty if there was no request, and stderr.
func detect(t *testing.T, query string, env ...string) (session, stderr string) {
	t.Helper()
	path := fakes(t, "")
	if err := os.WriteFile(filepath.Join(path, "rex-query"), []byte("#!/bin/sh\n"+query+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := spawnEnv(t, "", append(env, "PATH="+path), "--agent", "claude", "hi")

	if _, err := os.Stat(filepath.Join(path, "rex.args")); os.IsNotExist(err) {
		if code != 1 || stdout != "" {
			t.Errorf("exit %d, stdout %q, want exit 1 and no output without a launch", code, stdout)
		}
		return "", stderr
	}
	args := rexArgs(t, path)
	if code != 0 || slices.Index(args, "hi") != len(args)-1 {
		t.Errorf("exit %d, stderr %q, rex got %q, want exit 0 and one launch", code, stderr, args)
	}
	return args[slices.Index(args, "--session")+1], stderr
}

func TestWhoami(t *testing.T) {
	const failed = "nothing was launched: cannot look up the caller's Rex session: rex whoami: "

	tests := []struct {
		name, query, session, error string
	}{
		{"session", `[ "$*" = "whoami --json" ] && echo '{"session_id":"session:1","block_id":"block:1"}'`, "session:1", ""},
		{"missing session", `echo '{"account":"me"}'`, "", unidentified},
		{"null session", `echo '{"session_id":null}'`, "", unidentified},
		{"blank session", `echo '{"session_id":" "}'`, "", unidentified},
		{"failed query", "echo 'no server' >&2; exit 1", "", failed + "exit status 1"},
		{"malformed response", "echo session:1", "", failed + "invalid character"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			session, stderr := detect(t, test.query)
			if session != test.session || !strings.Contains(stderr, test.error) {
				t.Errorf("session %q, stderr %q, want session %q and error %q", session, stderr, test.session, test.error)
			}
		})
	}
}

func TestCodexCallerNeedsSession(t *testing.T) {
	session, stderr := detect(t, `echo '{"session_id":"session:wrong"}'`, "CODEX_THREAD_ID=thread")
	if session != "" || !strings.Contains(stderr, "pass --session") {
		t.Errorf("session %q, stderr %q, want no launch and advice to pass --session", session, stderr)
	}
}
