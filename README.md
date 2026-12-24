# rex-spawn

`rex-spawn` lets your agent launch another agent with a task in a background [Rex](https://www.superlogical.com/rex) tab. Supports Claude Code, Codex*, or Antigravity. An agent of one family say, Claude, can launch another agent of a different family, say Codex.

## Install

You need Rex, Go, and at least one of the `claude`, `codex`, or `agy` commands. Paste this into your favorite agent to install this on your machine:

```text
Install rex-spawn from https://github.com/safdariqbal/rex-spawn:

1. Clone the repository into a temporary directory.
2. In the clone, run `go install .` to install the binary.
3. Copy the clone's `skills/rex-spawn` directory to
   `~/.claude/skills/rex-spawn` for Claude Code, or to
   `~/.agents/skills/rex-spawn` for Codex and Antigravity. Replace any older copy instead of copying into it.
4. Check that plain `rex-spawn --help` works and runs the new binary.
```

To update, paste it again.

## Use

Start a new agent session in a Rex tab and ask for what you want:

> Use rex-spawn to have Codex review my uncommitted changes.
