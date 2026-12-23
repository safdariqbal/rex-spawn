package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const unidentified = "nothing was launched: cannot identify the caller's Rex session\n"

// detect launches claude. The fake rex answers every lookup by running the shell
// commands in query. detect returns the session the tab was requested in, which
// is empty if there was no request, and stderr.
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
	if code != 0 || stderr != "" || slices.Index(args, "hi") != len(args)-1 {
		t.Errorf("exit %d, stderr %q, rex got %q, want exit 0, no errors and one launch", code, stderr, args)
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

func TestCodexThread(t *testing.T) {
	const match = `{"program":"codex","chosen":true,"command":["codex","resume","thread"]}`
	const failed = "nothing was launched: cannot look up the caller's Rex session: rex "

	// Session 1 holds blocks a and b, and session 2 holds block c. It also holds
	// blocks that are not placed terminals, which fail if they are queried. So
	// does whoami, which must not be used for Codex.
	const layout = `
terminal='"creator_name":"com.superlogical.terminal"'
case "$*" in
"ls --json") echo '{"sessions":[{"session_id":"session:1"},{"session_id":"session:2"}]}' ;;
"block ls -s session:1 --json") echo '{"blocks":[{"block_id":"a",'$terminal',"placement":"placed"},{"block_id":"b",'$terminal',"placement":"placed"}]}' ;;
"block ls -s session:2 --json") echo '{"blocks":[{"block_id":"c",'$terminal',"placement":"placed"},{"block_id":"web","creator_name":"web","placement":"placed"},{"block_id":"hidden",'$terminal',"placement":"unplaced"}]}' ;;
"block call -s session:1 -b a program_resume_records") echo '{"records":['$a']}' ;;
"block call -s session:1 -b b program_resume_records") echo '{"records":['$b']}' ;;
"block call -s session:2 -b c program_resume_records") echo '{"records":['$c']}' ;;
*) echo "unexpected query: $*" >&2; exit 1 ;;
esac`

	tests := []struct {
		name, thread string
		a, b, c      string // resume records in each block
		session      string
		error        string
	}{
		{name: "match", thread: "thread", c: match, session: "session:2"},
		{name: "match with options", thread: "thread", b: `{"program":"codex","chosen":true,"command":["codex","resume","thread","--no-daemon"]}`, session: "session:1"},
		{name: "two panes in one session", thread: "thread", a: match, b: match, session: "session:1"},
		{name: "two sessions", thread: "thread", a: match, c: match, error: unidentified},
		{name: "blank thread", thread: " ", a: match, error: unidentified},
		{
			name: "no match", thread: "thread",
			a:     `{"program":"codex","chosen":true,"command":["codex","resume","other"]},{"program":"codex","chosen":true,"command":["codex"]}`,
			b:     `{"program":"codex","chosen":false,"command":["codex","resume","thread"]}`,
			c:     `{"program":"pi","chosen":true,"command":["pi","resume","thread"]},{"program":"codex","chosen":true,"command":["codex","fork","thread"]}`,
			error: "cannot identify the caller's Rex session. If this is your first turn",
		},
		// A match elsewhere cannot be trusted if another session was not checked.
		{name: "malformed records", thread: "thread", a: match, c: `{"command":"secret"}`, error: failed + "block: json: "},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			session, stderr := detect(t, layout, "REX_BLOCK=block:wrong", "CODEX_THREAD_ID="+test.thread, "a="+test.a, "b="+test.b, "c="+test.c)
			if session != test.session || !strings.Contains(stderr, test.error) || strings.Contains(stderr, "secret") {
				t.Errorf("session %q, stderr %q, want session %q and error %q without the resume command", session, stderr, test.session, test.error)
			}
		})
	}
}
