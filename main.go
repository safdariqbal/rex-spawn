// Command rex-spawn launches interactive coding agents in Rex tabs.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
)

const usage = `usage: rex-spawn <claude|codex|agy> <prompt> --session <id|label> [--title t] [--model m] [--reasoning r] [--cwd dir]
Put a prompt that starts with a dash last, after --`

type request struct {
	agent, prompt, session, title, model, reasoning, cwd string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "rex-spawn:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	r, err := parse(args)
	if err != nil {
		return err
	}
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
	place := []string{"window", "new", label, "--session", r.session, "--cwd", cwd, "--focus=false", "--json", "--"}
	rex := exec.Command("rex", append(place, command...)...)
	rex.Stderr = os.Stderr
	out, err := rex.Output()
	if rex.Process == nil { // Rex never started, so it may not be installed.
		return fmt.Errorf("nothing was launched: %w", err)
	}
	// Rex exits 3 when a session name matches nothing or more than one thing.
	// It has said why on stderr.
	if rex.ProcessState.ExitCode() == 3 {
		return fmt.Errorf("rex did not open the tab: %w", err)
	}
	var created struct {
		WindowID string `json:"window_id"`
	}
	if err == nil && (json.Unmarshal(out, &created) != nil || created.WindowID == "") {
		err = fmt.Errorf("unexpected response %.200q", out)
	}
	// Any other failure, such as a timeout, can come after Rex made the tab.
	if err != nil {
		return fmt.Errorf("rex did not confirm the launch, so the tab may or may not be open. Check the session before launching again: %w", err)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]string{
		"status": "launched", "provider": r.agent, "title": title, "cwd": cwd,
	})
}

func parse(args []string) (request, error) {
	var r request
	flags := flag.NewFlagSet("rex-spawn", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&r.session, "session", "", "")
	flags.StringVar(&r.title, "title", "", "")
	flags.StringVar(&r.model, "model", "", "")
	flags.StringVar(&r.reasoning, "reasoning", "", "")
	flags.StringVar(&r.cwd, "cwd", ".", "")

	// Nothing after -- is an option. Split it off here because the loop below
	// would forget it had seen the marker.
	var literal []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, literal = args[:i], args[i+1:]
	}

	// Parse stops at the first argument that is not an option, so resume
	// after each one to allow options between the agent and the prompt.
	var positional []string
	for {
		if err := flags.Parse(args); err != nil {
			return r, fmt.Errorf("%w\n%s", err, usage)
		}
		if flags.NArg() == 0 {
			break
		}
		positional = append(positional, flags.Arg(0))
		args = flags.Args()[1:]
	}

	positional = append(positional, literal...)

	if len(positional) != 2 || positional[1] == "" {
		return r, fmt.Errorf("expected an agent and one non-empty prompt (quote a prompt that contains spaces)\n%s", usage)
	}
	r.agent, r.prompt = positional[0], positional[1]
	if !slices.Contains([]string{"claude", "codex", "agy"}, r.agent) {
		return r, fmt.Errorf("unsupported agent %q: use claude, codex, or agy", r.agent)
	}
	if strings.TrimSpace(r.session) == "" {
		return r, errors.New("--session is required: pass a Rex session ID or label that is not blank")
	}
	return r, nil
}
