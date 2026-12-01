# Using myna with your agent

myna is a CLI under everything else. Any agent that can run a shell command can keep the log; the part that makes it automatic is an instruction telling the agent when to run `myna add`.

There are two layers:

- **The instruction** tells the agent to check whether the folder is client work, log finished work, and tell you what it logged. Every agent has a file it reads at the start of a session, or a hook that can inject one.
- **The skills** in [`skills/`](../skills) carry the detail: the wording rules, picking a project, fixing an item, and the invoice workflow. Agents that support skills load them only when a task needs them.

Claude Code gets both from the [plugin](../README.md#install). The rest of this page is for the other agents.

## The instruction

Copy this into `AGENTS.md`, a Cursor rule, or whatever file your agent reads at the start of a session:

```md
## Work log (myna)

This may be client work. Run `myna where` at the start of a session. If it reports no client, this
is not myna work and you can ignore the rest. If it names a client:

- Log each finished piece of work before ending the turn, without being asked: a fix, a feature
  slice, a PR review, an investigation that reached a conclusion, a doc, or a meeting the user
  mentions.
- Start each item with a past-tense verb (merged, built, reviewed, wrote, planned, met) and put
  its refs after the text: `ABC-123` for a ticket, `#45` or `repo#45` for a PR. `myna kinds` lists
  the verbs, and `myna help` lists the commands.
- Tell the user in one line what you logged.
- For invoices, weekly updates and brag docs, use `myna report`; the report skill, if installed,
  has the full workflow.
```

`myna where` is cheap. It prints the client, the folder that matched, and how a bare `#123` will be written. If nothing matches, it exits non-zero and says so; that just means the folder is not client work.

The same text is in [`docs/agents-snippet.md`](agents-snippet.md), for harnesses that can load an instruction file by path.

## Skills

The two skills are plain `SKILL.md` files, so they work in any agent that supports skills:

| Skill | Does |
|---|---|
| [`skills/log`](../skills/log/SKILL.md) | Logging an item, picking its project, fixing or removing one, setting up a client |
| [`skills/report`](../skills/report/SKILL.md) | Invoices (sources, drafts, check, report, close), weekly updates, brag docs, new sources |

`go install` only installs the binary, so keep a clone of this repo for the skills:

```sh
git clone https://github.com/costasmicha/myna ~/src/myna
```

The skill text names `${CLAUDE_PLUGIN_ROOT}` for Claude Code. Elsewhere, ignore that path: `myna` is the binary on your PATH (`go install` puts it in `$(go env GOPATH)/bin`, or use a release).

## Claude Code

```sh
claude plugin marketplace add costasmicha/myna
claude plugin install myna@myna
```

The plugin adds the `SessionStart` hook and both skills. Nothing else to do.

## OpenCode

OpenCode reads `AGENTS.md` from the project and from `~/.config/opencode/AGENTS.md`, and loads skills from `.opencode/skills/` (project) or `~/.config/opencode/skills/` (global).

1. Put the instruction above in `AGENTS.md` at the client's folder, or in the global file.
2. Copy the skills:

```sh
mkdir -p .opencode/skills
cp -R ~/src/myna/skills/log .opencode/skills/log
cp -R ~/src/myna/skills/report .opencode/skills/report
```

For every project, use `~/.config/opencode/skills/` instead:

```sh
mkdir -p ~/.config/opencode/skills
cp -R ~/src/myna/skills/log ~/.config/opencode/skills/log
cp -R ~/src/myna/skills/report ~/.config/opencode/skills/report
```

To keep the instruction in one file rather than in each project's `AGENTS.md`, point OpenCode at the snippet in your clone:

```json
{
  "$schema": "https://opencode.ai/config.json",
  "instructions": ["~/src/myna/docs/agents-snippet.md"]
}
```

OpenCode also reads `.claude/skills`, but the Claude plugin installs its skills in its own plugin folder, so copying them is the reliable path.

## Cursor

Cursor reads `AGENTS.md` in the project root, or project rules in `.cursor/rules/*.mdc`.

Either use `AGENTS.md`, or make a rule. The file must end in `.mdc`:

`.cursor/rules/myna.mdc`

```md
---
description: Log finished work in myna
alwaysApply: true
---

<paste the instruction above here>
```

Paste the instruction above in place of the last line, keeping the front matter.

Cursor can also inject the instruction at session start, which picks up the client from the folder without repeating it in a rule. Add a project hook:

`.cursor/hooks.json`

```json
{
  "version": 1,
  "hooks": {
    "sessionStart": [
      { "command": ".cursor/hooks/myna-session-start.sh", "timeout": 60 }
    ]
  }
}
```

`.cursor/hooks/myna-session-start.sh`

```sh
#!/bin/sh
# Cursor's sessionStart expects JSON; myna prints the line as plain text.
ctx=$(myna hook session-start 2>/dev/null) || exit 0
[ -n "$ctx" ] || exit 0
printf '%s' "$ctx" | jq -Rs '{additional_context: .}'
```

Make it executable with `chmod +x .cursor/hooks/myna-session-start.sh`. Cursor runs project hooks from the project root, so `myna` sees the folder the session started in. The wrapper needs `jq`; without it, the rule above is enough. Outside a client folder, `myna hook session-start` prints nothing and the hook adds no context.

## Codex

Codex reads `AGENTS.md` from the project root down to the current directory, and `~/.codex/AGENTS.md` for every project. Put the instruction in one of them. When instructions look stale, start a new Codex session; the instruction chain is built when a session starts.

## Any other agent

- If it reads `AGENTS.md`, use the instruction above.
- If it can run a command at session start, run `myna hook session-start`. It reads an optional `{"cwd": "..."}` from stdin, otherwise uses its working directory, and prints the instruction with the client's name when the folder belongs to a client. It prints nothing anywhere else and never fails a session.
- If it supports skills, copy `skills/log` and `skills/report` into its skill directory.

## Check it works

From the folder you told myna about:

```sh
myna where
```

It should name the client. Then ask the agent to do one small piece of work and finish the turn. `myna last` should show the item it wrote, and the agent should have told you what it logged.

If the agent writes nothing:

- Confirm the instruction file is one the agent reads. A project `AGENTS.md` must be at or above the folder the session starts in; some agents only read the file at the repository root.
- Run `myna where` yourself in that folder. If it matches no client, see [setting up a client](../skills/log/setup.md) or run `myna where --save <slug>` from the right folder.
- If `myna` is not found, check `$(go env GOPATH)/bin` is on your PATH.
- If `myna add` refuses an item, it prints the rule it broke and writes nothing. `myna kinds` lists the verbs and `myna help` lists the commands.

## Attribution

myna records whether an event came from an agent or a person. Claude Code is detected automatically. For other agents, set `MYNA_BY=agent` in the environment the agent runs commands in, so `myna history` shows the agent rather than a person.
