---
name: rex-spawn
description: Launch Claude Code, Codex, or Antigravity (agy) as an interactive agent in a background Rex tab. Use when delegating work to a different agent family, or when the user wants a delegated agent they can watch and talk to in Rex.
---

# rex-spawn

## When to use it

Prefer your own native subagents for work within your own agent family, and `rex-spawn` for another family. You can use either, and may launch your own family with `rex-spawn`. You decide what to delegate, prepare any worktrees, coordinate the agents, and combine their results.

## 1. Establish the target session

Do this before every launch. If the user named the session to use, pass that ID or label and skip the lookup.

Otherwise you need the ID of your own session. **Stop and tell the user that you cannot establish your session** if Rex or your harness has told you it can't tell which pane you're in, your pane information disagrees with `REX_BLOCK`, or the lookup below fails. Do not guess, use the focused or only session, or ask for an ID or label. `REX_BLOCK` is inherited and can name another terminal's pane, for example when Codex runs commands in its shared background process. A live pane ID proves nothing on its own, so the lookup checks that your shell really runs inside that pane:

```sh
(
  root=$(rex block call -b "${REX_BLOCK:?}" process | jq -er .child.pid) || exit 1
  pid=$$
  while [ "$pid" != "$root" ] && [ "$pid" -gt 1 ]; do pid=$(ps -o ppid= -p "$pid" | tr -d ' '); done
  [ "$pid" = "$root" ] && rex whoami --json | jq -er .session_id
)
```

It worked only if it exits zero and prints one session ID.

## 2. Launch

Pass the prompt through a quoted heredoc so your shell does not expand anything in it. Put every option first, then `--`, then the prompt as one quoted argument. Always include the `--`: without it, a prompt that starts with a dash is read as an option. This form works in bash and zsh:

```sh
session='the ID or label from step 1'
task=
IFS= read -r -d '' task <<'PROMPT' || true
Review the uncommitted changes in this repository for correctness.
Write your findings to review.md. Don't edit other files.
PROMPT
rex-spawn --session "$session" --agent codex --title "Review changes" -- "$task"
```

| Option | Use | If omitted |
| --- | --- | --- |
| `--session` | The session from step 1 | Error |
| `--agent` | `claude`, `codex`, or `agy` | Error |
| `--title` | Tell assignments apart. The tab reads `<agent>: <title>` | Agent name |
| `--model` | A model name the target agent accepts | Its configured default |
| `--reasoning` | A reasoning effort the target agent accepts | Its configured default |
| `--cwd` | Directory to work in, such as a worktree. Absolute, or relative to yours. An empty value is an error | Your current directory |

Model and reasoning values are passed through unchecked, so leave them out unless you need them.

Write a self-contained prompt. The new agent has none of your context, so state the goal, the relevant paths, the constraints, and where to leave its results. Write it as full sentences: a lone word, an option name, or a leading `/` can be run as a command or refused by the agent instead of read as your task.

## 3. Read the result

Success is exit status zero and one JSON object on stdout with `status` (`launched`), `provider`, `title`, and `cwd`. `title` leaves out the `<agent>:` prefix of the tab label. Success means Rex created the tab and accepted the command. It does not mean that the agent was found inside the tab, is ready, has read the prompt, or has finished, or that it accepted the model and reasoning values. `rex-spawn` does not wait or collect results.

A failure exits nonzero with nothing on stdout. Read the error and take the first case that applies:

1. A label matches several sessions: stop and tell the user. Never pick one of the candidates Rex lists.
2. `nothing was launched`, `rex did not open the tab`, or a complaint about your arguments: fix the cause and run again.
3. `the tab may or may not be open`, or anything else: look for the tab in the session you launched into with `rex window ls -s "${session:?}"`, setting `session` again if your shell is new. If the tab is there, do not launch again. If you cannot tell whether it opened, stop and tell the user. A distinct `--title` helps you recognize it.

Never retry in a different session.

## Sandboxes

The lookup, `rex-spawn`, and `rex window ls` need the Rex server socket, and the lookup also needs `ps`. If your sandbox blocks these, request approval to run the command outside the sandbox. Do not change permission settings. If you cannot get approval, stop and tell the user.
