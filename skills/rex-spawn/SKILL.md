---
name: rex-spawn
description: Launch Claude Code, Codex, or Antigravity (agy) as an interactive agent in a background Rex tab. Use when delegating work to a different agent family, or when the user wants a delegated agent they can watch and talk to in Rex.
---

# rex-spawn

Prefer your own native subagents for work within your own agent family, and `rex-spawn` for another family or when the user wants to watch the agent. You decide what to delegate, prepare any worktrees, coordinate the agents, and combine their results.

Run `rex-spawn --help` for the options and output.

## Launch

Pass the prompt through a quoted heredoc so your shell does not expand anything in it. This form works in bash and zsh:

```sh
IFS= read -r -d '' task <<'PROMPT' || true
Review the uncommitted changes in this repository for correctness.
Write your findings to review.md. Don't edit other files.
PROMPT
rex-spawn --agent codex --title "Review changes" -- "$task"
```

Give each launch a distinct `--title` so you can find its tab later. Leave out `--model` and `--reasoning` unless you need them.

The new agent has none of your context, and `rex-spawn` does not bring back its results. State the goal, the relevant paths, the constraints, and where to leave the results. Write full sentences: a lone word or a leading `/` can be run as a command instead of read as your task.

A successful launch does not mean the agent started or accepted the model. Check for its results before you rely on them.

## If it fails

Fix what the error names and run again, with two exceptions:

- If it cannot identify your Rex session, stop and report the error to the user. Do not work around it.
- If the tab may be open, or the command ended without a result or an error, look for the tab with `rex window ls -A` before launching again. If it is there, do not launch again. If you cannot tell, stop and tell the user.

## Sandboxes

`rex-spawn` and `rex` need the Rex server socket. If your sandbox blocks it, request approval to run the command outside the sandbox. Do not change permission settings. If you cannot get approval, stop and tell the user.
