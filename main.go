// Command rex-spawn launches interactive coding agents in Rex tabs.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

type request struct {
	agent, prompt, title, model, reasoning, cwd string
}

func main() {
	if err := run(parse()); err != nil {
		fmt.Fprintln(os.Stderr, "rex-spawn:", err)
		os.Exit(1)
	}
}

func run(r request) error {
	// Rex does not start a tab in our directory unless it is told to, and it
	// uses the home directory, without an error, if it cannot use the one given.
	// Moving there first catches a bad --cwd and resolves a relative one.
	if err := os.Chdir(r.cwd); err != nil {
		return fmt.Errorf("cannot use --cwd %q: %w", r.cwd, err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	// Catch a missing provider here, where the caller can see it. The tab's own
	// PATH can still differ from this one.
	if _, err := exec.LookPath(r.agent); err != nil {
		return fmt.Errorf("nothing was launched: %w", err)
	}

	session, err := callerSession()
	if err != nil {
		return fmt.Errorf("nothing was launched: %w", err)
	}

	// The tab runs this command. Rex passes each word on as it is, so none of
	// them needs shell quoting.
	command := []string{r.agent}
	// A value is joined to its option with = so that one starting with a dash
	// is not read as another option.
	if r.model != "" {
		command = append(command, "--model="+r.model)
	}
	if r.reasoning != "" {
		if r.agent == "codex" {
			// Codex reads the value as TOML, where true or 1 is not text. A JSON
			// string is a TOML string once DEL is escaped too, and encoding a
			// string cannot fail.
			quoted, _ := json.Marshal(r.reasoning)
			value := strings.ReplaceAll(string(quoted), "\x7f", `\u007f`)
			command = append(command, "-c", "model_reasoning_effort="+value)
		} else {
			command = append(command, "--effort="+r.reasoning)
		}
	}
	if r.agent == "agy" {
		// agy does not take a bare prompt. This flag sends it and stays open.
		// The value is attached so that --help is not read as a request for help.
		command = append(command, "--prompt-interactive="+r.prompt)
	} else {
		// After -- a prompt that starts with a dash is not read as an option.
		// Codex also stops reading it as a subcommand. Claude Code does not.
		command = append(command, "--", r.prompt)
	}
	// Rex reads a label that begins with a dash as an option. Leading with the
	// provider name prevents that.
	label, title := r.agent, r.agent
	if r.title != "" {
		label, title = r.agent+": "+r.title, r.title
	}
	place := []string{"window", "new", label, "--session", session, "--cwd", cwd, "--focus=false", "--json", "--"}
	rex := exec.Command("rex", append(place, command...)...)
	rex.Stderr = os.Stderr
	out, err := rex.Output()
	if rex.Process == nil { // Rex never started. The prompt may be too long.
		return fmt.Errorf("nothing was launched: %w", err)
	}
	// Rex exits 3 when it cannot find the session, which may have just closed. It
	// has said why on stderr.
	if rex.ProcessState.ExitCode() == 3 {
		return fmt.Errorf("rex did not open the tab: %w", err)
	}
	var created struct {
		WindowID string `json:"window_id"`
	}
	if err == nil && (json.Unmarshal(out, &created) != nil || strings.TrimSpace(created.WindowID) == "") {
		err = fmt.Errorf("unexpected response %.200q", out)
	}
	// Any other failure, such as a timeout, can come after Rex made the tab.
	if err != nil {
		return fmt.Errorf("rex did not confirm the launch, so the tab may or may not be open. Check session %q before launching again: %w", session, err)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]string{
		"status": "launched", "provider": r.agent, "title": title, "cwd": cwd,
	})
}

// parse reads the command line. If it is wrong, parse reports why and exits.
func parse() request {
	var r request
	flag.StringVar(&r.agent, "agent", "", "`agent` to launch: claude, codex, or agy (required)")
	flag.StringVar(&r.title, "title", "", "`title` that tells this tab apart, shown as \"<agent>: <title>\" (default the agent name)")
	flag.StringVar(&r.model, "model", "", "`model` name, passed to the agent unchecked (default the agent's own setting)")
	flag.StringVar(&r.reasoning, "reasoning", "", "reasoning `effort`, passed to the agent unchecked (default the agent's own setting)")
	flag.StringVar(&r.cwd, "cwd", ".", "`directory` the agent works in")
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), `usage: rex-spawn --agent <claude|codex|agy> [options] -- <prompt>

Opens the agent in a background tab of the Rex session you are running in and
gives it the prompt. Without the --, a prompt that starts with a dash is read
as an option.

On success it prints a JSON object with status, provider, title, and cwd. That
means Rex opened the tab. It does not wait for the agent to start or finish.

`)
		flag.PrintDefaults()
	}
	flag.Parse()

	if !slices.Contains([]string{"claude", "codex", "agy"}, r.agent) {
		reject("--agent must be claude, codex, or agy")
	}
	if flag.NArg() != 1 || flag.Arg(0) == "" {
		reject("expected one non-empty prompt after the options (quote a prompt that contains spaces)")
	}
	r.prompt = flag.Arg(0)
	return r
}

// reject reports a bad command line the way flag.Parse does.
func reject(problem string) {
	fmt.Fprintln(flag.CommandLine.Output(), problem)
	flag.Usage()
	os.Exit(2)
}
