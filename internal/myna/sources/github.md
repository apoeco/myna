---
description: merged PRs, reviews, open PRs and commit days (built into myna suggest), plus issues
finds: shipped, built, reviewed, planned
needs: gh, signed in (gh auth login)
---

# GitHub

## Find work

Run `myna suggest <from> <to> --write`. It looks at the user's merged PRs, reviews and open PRs in `github-org`, and the git repos under the client's folders. Each gap it can place in a project becomes a draft; the rest it prints as commands to finish: amends to existing items, adds whose project you fill in from the tracker, and days with commits but nothing logged (ask the user what those were).

When the tracker is GitHub Issues, also list issues, limited to `myna config get github-org` when it's set:

- `gh search issues --author=@me --created=">=<from>" --json number,title,repository,createdAt,url`: issues the user filed.
- `gh search issues --assignee=@me --updated=">=<from>" --json number,title,repository,closedAt,url`: issues they worked on. Skip any that an item in the range already names.

## Turn it into items

An issue filed is a **filed** item on the day it was created:

    myna add "filed <what the issue asks for>" <repo>#<n> -p "<project>" -d <day> --draft --source github:filed:<owner>/<repo>#<n>

## Project for an item

When the tracker is GitHub Issues: if the issue is in a GitHub Project (`gh issue view <n> --json projectItems`), the item's project is that project's title. Otherwise it's the repository name. If the log already uses a different convention (see `myna projects`), follow the log.
