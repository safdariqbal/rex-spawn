---
name: rex-spawn
description: Launch Claude Code, Codex, or Antigravity (agy) as an interactive agent in a background Rex tab. Use when delegating work to a different agent family, or when the user wants a delegated agent they can watch and talk to in Rex.
---

# rex-spawn

## When to use it

Prefer your own native subagents for work within your own agent family, and `rex-spawn` for another family. You can use either, and may launch your own family with `rex-spawn`. You decide what to delegate, prepare any worktrees, coordinate the agents, and combine their results.

## 1. Launch

`rex-spawn` finds the Rex session you are running in and opens the tab there. You do not pass a session.

Pass the prompt through a quoted heredoc so your shell does not expand anything in it. Put every option first, then `--`, then the prompt as one quoted argument. Always include the `--`: without it, a prompt that starts with a dash is read as an option. This form works in bash and zsh:

```sh
task=
IFS= read -r -d '' task <<'PROMPT' || true
Review the uncommitted changes in this repository for correctness.
Write your findings to review.md. Don't edit other files.
PROMPT
rex-spawn --agent codex --title "Review changes" -- "$task"
```

| Option | Use | If omitted |
| --- | --- | --- |
| `--agent` | `claude`, `codex`, or `agy` | Error |
| `--title` | Tell assignments apart. The tab reads `<agent>: <title>` | Agent name |
| `--model` | A model name the target agent accepts | Its configured default |
| `--reasoning` | A reasoning effort the target agent accepts | Its configured default |
| `--cwd` | Directory to work in, such as a worktree. Absolute, or relative to yours. An empty value is an error | Your current directory |

Model and reasoning values are passed through unchecked, so leave them out unless you need them.

Write a self-contained prompt. The new agent has none of your context, so state the goal, the relevant paths, the constraints, and where to leave its results. Write it as full sentences: a lone word, an option name, or a leading `/` can be run as a command or refused by the agent instead of read as your task.

## 2. Read the result

Success is exit status zero and one JSON object on stdout with `status` (`launched`), `provider`, `title`, and `cwd`. `title` leaves out the `<agent>:` prefix of the tab label. Success means Rex created the tab and accepted the command. It does not mean that the agent was found inside the tab, is ready, has read the prompt, or has finished, or that it accepted the model and reasoning values. `rex-spawn` does not wait or collect results.

A failure exits nonzero with nothing on stdout. Read the error and take the first case that applies:

1. `cannot identify the caller's Rex session`: stop and report the error to the user. Do not guess a session, change environment variables, or ask for a session ID. If you are Codex and this is your first turn, tell the user to ask you again: Codex only tells Rex which terminal you are in once that turn ends.
2. `nothing was launched`, `rex did not open the tab`, or a complaint about your arguments: fix the cause and run again. If you cannot fix it, stop and tell the user.
3. `the tab may or may not be open`, or anything else: look for the tab with `rex window ls -s <session>`, using the session ID in the error. If the tab is there, do not launch again. If you cannot tell whether it opened, stop and tell the user. A distinct `--title` helps you recognize it.

Never launch in a different session instead.

## Sandboxes

`rex-spawn` and `rex window ls` need the Rex server socket. If your sandbox blocks it, request approval to run the command outside the sandbox. Do not change permission settings. If you cannot get approval, stop and tell the user.
