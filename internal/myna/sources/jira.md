---
description: tickets filed and worked on in Jira, and each ticket's project
finds: planned, built, shipped
needs: the Atlassian MCP tools, or a Jira CLI (acli, jira)
---

# Jira

Use whatever Jira access this session has: the Atlassian MCP tools, or a Jira CLI the user has set up (`acli`, `jira`). If there's none, ask the user to name the project and tickets themselves.

## Find work

Run both searches for the range and read every page:

- `assignee = currentUser() AND updated >= "<from>" ORDER BY updated`: tickets the user worked on.
- `reporter = currentUser() AND created >= "<from>" ORDER BY created`: tickets they filed.

## Turn it into items

- **Filed:** a ticket created in the range is a **filed** item on its creation day: `myna add "filed <what it asks for>" <KEY-1> -p "<project>" -d <day> --draft --source jira:filed:<KEY-1>`.
- **Worked on:** draft an item only for a ticket no item in the range names (`myna ls <from> <to> --style short`), on the day the issue history puts the work (moved to In Progress or Done), with `--source jira:worked:<KEY-1>@<day>`.
- Tickets closed in bulk by a release belong in that release's item.

## Project for an item

Fetch the issue. If it has a parent epic, the item's project is the epic's name; otherwise it's the Jira project's name. Spell it exactly as Jira does. If the log already uses a different convention (see `myna projects`), follow the log.

If `myna config get jira-site` is blank, propose the issue's host (`acme.atlassian.net`) and save it with `myna config set jira-site <host>`, so ticket refs become links.
