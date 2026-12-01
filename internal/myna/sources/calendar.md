---
description: meetings from the user's calendar
finds: met
needs: calendar tools in the agent (Google Calendar or Notion Calendar connector, or gcalcli)
---

# Calendar

Use whatever calendar access this session has: a Google Calendar connector, Notion Calendar tools, or `gcalcli`. If there's none, ask the user which meetings they had.

## Find work

List the events between `<from>` and `<to>` on the user's work calendar, every page. Keep an event when:

- the user accepted it or organised it (not declined, not "maybe" unless they say they went),
- it has at least one other person in it,
- it isn't all-day, out of office, focus time or a personal block.

## Turn it into items

One item per meeting, on the local day it started, worded `met for <what it was about>, <length>`: `met for weekly planning, 1h`, `met with design about the checkout flow, 30m`. Keep titles client-facing: drop internal codenames and people's private details.

- **Project:** when the title or description names a ticket or a tracker project, that project (look the ticket up with the tracker's source). Otherwise leave `-p` off and the meeting goes under the client's `fallback met` (Meetings).
- **Routine meetings** are the titles in `myna config get routine`. Add them without asking, as real items (no `--draft`).
- **Key:** the event's id, which for a recurring meeting is the id of that one occurrence.

      myna add "met for <subject>, <length>" -d <day> --draft --source calendar:<event id>

## Leave out

Declined and cancelled events, events with no one else in them, and anything the user says was personal.
