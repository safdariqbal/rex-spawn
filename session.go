package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// rexSession is the part of Rex's session and whoami responses that we use.
type rexSession struct {
	SessionID string `json:"session_id"`
}

// callerSession returns the ID of the Rex session containing the calling
// agent. It reports an error if it cannot identify exactly one session.
func callerSession() (string, error) {
	// whoami trusts the REX_BLOCK it inherits. Codex can run commands in a
	// background process shared by several terminals, where REX_BLOCK may name
	// another terminal's pane and whoami would answer with the wrong session.
	if _, ok := os.LookupEnv("CODEX_THREAD_ID"); ok {
		return "", errors.New("cannot detect the Rex session of a Codex caller: pass --session")
	}
	var session rexSession
	if err := rexJSON(&session, "whoami", "--json"); err != nil {
		return "", err
	}
	// whoami succeeds without a session when REX_BLOCK is unset or stale. Rex
	// would read a blank session as permission to choose one itself.
	if strings.TrimSpace(session.SessionID) == "" {
		return "", errors.New("cannot identify the caller's Rex session")
	}
	return session.SessionID, nil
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
