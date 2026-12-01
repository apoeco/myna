---
description: Notion pages the user wrote or edited
finds: wrote
needs: the Notion MCP tools
---

# Notion

Use the Notion MCP tools. If they aren't connected, ask the user which docs they wrote.

## Find work

Search for pages the user created or edited between `<from>` and `<to>`: sort by last edited time and read pages back until they're older than `<from>`, keeping those the user created or last edited. Fetch a page to see its title, what it's about, and any ticket keys in it.

## Turn it into items

One item per page per day the user worked on it, with a **wrote** verb (`wrote`, `drafted`, `documented`, `specified`): `wrote the order totals spec`. A page edited across several days in the range gets one item, on the day of the main work, unless the user says otherwise.

- **Ref:** `notion:<page id>` when `myna config get link notion` is set (with `{}` where the id goes); otherwise propose `myna config set link notion https://www.notion.so/<workspace>/{}` to the user first. A full Notion URL also works once its host is in `link-hosts`.
- **Project:** the tracker project of a ticket the page names, else ask.
- **Key:** `notion:<page id>@<day>`.

      myna add "wrote <what the page is>" notion:<page id> <KEY-1> -p "<project>" -d <day> --draft --source notion:<page id>@<day>

## Leave out

Personal pages, meeting notes that only repeat a meeting already logged, and pages where the user only fixed a typo.
