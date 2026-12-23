package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// The types below hold the parts of Rex's JSON responses that we use.

// rexSession is both an entry in sessionList and the answer from whoami.
type rexSession struct {
	SessionID string `json:"session_id"`
}

type sessionList struct {
	Sessions []rexSession `json:"sessions"`
}

// rexBlock is a block in a Rex session, such as a terminal.
type rexBlock struct {
	BlockID     string `json:"block_id"`
	CreatorName string `json:"creator_name"`
	Placement   string `json:"placement"`
}

type blockList struct {
	Blocks []rexBlock `json:"blocks"`
}

// resumeRecord is how a program running in a terminal can be resumed. Command
// can hold sensitive arguments, so it must never be run or printed.
type resumeRecord struct {
	Program string   `json:"program"`
	Command []string `json:"command"`
	Chosen  bool     `json:"chosen"`
}

type resumeRecords struct {
	Records []resumeRecord `json:"records"`
}

var errUnidentified = errors.New("cannot identify the caller's Rex session")

// callerSession returns the ID of the Rex session containing the calling
// agent. It reports an error if it cannot identify exactly one session.
func callerSession() (string, error) {
	// whoami trusts the REX_BLOCK it inherits. Codex can run commands in a
	// background process shared by several terminals, where REX_BLOCK may name
	// another terminal's pane and whoami would answer with the wrong session.
	// Codex does tell each command its thread, and tells Rex which thread each
	// terminal shows, so we look for the terminal showing the caller's thread.
	if threadID, ok := os.LookupEnv("CODEX_THREAD_ID"); ok {
		return codexSession(threadID)
	}
	// Claude Code and Antigravity run commands inside their own pane, so
	// REX_BLOCK is right for them. They do not reliably tell Rex their thread.
	var session rexSession
	if err := rexJSON(&session, "whoami", "--json"); err != nil {
		return "", err
	}
	// whoami succeeds without a session when REX_BLOCK is unset or stale. Rex
	// would read a blank session as permission to choose one itself.
	if strings.TrimSpace(session.SessionID) == "" {
		return "", errUnidentified
	}
	return session.SessionID, nil
}

// codexSession returns the ID of the only Rex session with a terminal that
// shows the given Codex thread.
func codexSession(threadID string) (string, error) {
	if strings.TrimSpace(threadID) == "" {
		return "", errUnidentified
	}
	var list sessionList
	if err := rexJSON(&list, "ls", "--json"); err != nil {
		return "", err
	}
	var found string
	for _, session := range list.Sessions {
		shown, err := showsThread(session.SessionID, threadID)
		if err != nil {
			return "", err
		}
		if !shown {
			continue
		}
		if found != "" {
			return "", errUnidentified
		}
		found = session.SessionID
	}
	if found == "" {
		return "", fmt.Errorf("%w. If this is your first turn, ask the user to send the request again, because Codex only tells Rex your thread once that turn ends", errUnidentified)
	}
	return found, nil
}

// showsThread reports whether a terminal in the Rex session shows the given
// Codex thread.
func showsThread(sessionID, threadID string) (bool, error) {
	var list blockList
	if err := rexJSON(&list, "block", "ls", "-s", sessionID, "--json"); err != nil {
		return false, err
	}
	for _, block := range list.Blocks {
		if block.CreatorName != "com.superlogical.terminal" || block.Placement != "placed" {
			continue
		}
		var resume resumeRecords
		if err := rexJSON(&resume, "block", "call", "-s", sessionID, "-b", block.BlockID, "program_resume_records"); err != nil {
			return false, err
		}
		// The command is codex resume THREAD, and options can follow.
		if slices.ContainsFunc(resume.Records, func(r resumeRecord) bool {
			return r.Program == "codex" && r.Chosen && len(r.Command) >= 3 &&
				r.Command[1] == "resume" && r.Command[2] == threadID
		}) {
			return true, nil
		}
	}
	return false, nil
}

// rexJSON runs a read-only Rex command and decodes its JSON output into result.
func rexJSON(result any, args ...string) error {
	rex := exec.Command("rex", args...)
	rex.Stderr = os.Stderr
	out, err := rex.Output()
	if err == nil {
		err = json.Unmarshal(out, result)
	}
	if err != nil {
		return fmt.Errorf("cannot look up the caller's Rex session: rex %s: %w", args[0], err)
	}
	return nil
}
