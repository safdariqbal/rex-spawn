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

const usage = `usage: rex-spawn <claude|codex|agy> <prompt> --session <id|label> [--title t] [--model m] [--reasoning r] [--cwd dir]`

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
	// Rex does not start a tab in our directory unless it is told to.
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	// The tab runs this command. Rex passes each word on as it is, so none of
	// them needs shell quoting.
	command := []string{r.agent, r.prompt}
	if r.agent == "agy" {
		// agy does not take a bare prompt. This flag sends it and stays open.
		command = []string{r.agent, "--prompt-interactive", r.prompt}
	}
	place := []string{"window", "new", r.agent, "--session", r.session, "--cwd", cwd, "--focus=false", "--"}
	rex := exec.Command("rex", append(place, command...)...)
	rex.Stderr = os.Stderr
	if err := rex.Run(); err != nil {
		return fmt.Errorf("rex did not open the tab: %w", err)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]string{
		"status": "launched", "provider": r.agent, "title": r.agent, "cwd": cwd,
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
	flags.StringVar(&r.cwd, "cwd", "", "")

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
