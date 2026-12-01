---
description: tickets filed and worked on in Linear, and each ticket's project
finds: planned, built, shipped
needs: the Linear MCP tools
---

# Linear

Use the Linear MCP tools. If they aren't connected, ask the user to connect Linear, or to name the project and tickets themselves.

## Find work

Run both queries for the range's start date and read every page (follow `cursor` while `hasNextPage` is true):

- `list_issues` with `assignee: "me"` and `updatedAt: <from>`: tickets the user worked on.
- `list_issues` with `creator: "me"` and `createdAt: <from>`: tickets they filed.

## Turn it into items

- **Filed:** a ticket created in the range is a **filed** item on its creation day. Several tickets filed together for one piece of work are one item with all their keys.

      myna add "filed <what the ticket asks for>" <KEY-1> -p "<project>" -d <day> --draft --source linear:filed:<KEY-1>

- **Worked on:** most of this is already logged through its PR. Draft an item only for a ticket that no item in the range names (`myna ls <from> <to> --style short` shows the refs), on the day `startedAt` or `completedAt` puts the work, with a **built** or **researched** verb, and `--source linear:worked:<KEY-1>@<day>`.
- Tickets completed in bulk by a release belong in that release's item, not as separate items.

## Project for an item

`get_issue` with the ticket key and `fields: ["title", "project", "url"]`. The item's project is the issue's project name, spelled exactly. An issue with no project falls back to `myna projects`.

The issue URL also carries the workspace slug (`linear.app/<slug>/issue/...`). If `myna config get linear-workspace` is blank, propose that slug to the user and save it with `myna config set linear-workspace <slug>`, so ticket refs become links.
