---
name: slack-cli
description: Use this skill to run shell commands against Slack using the slack-cli tool. Use when reading Slack messages, searching channels, fetching threads, checking unreads, listing channels or users, downloading files, or inspecting user groups via the terminal. No running server is required — the CLI calls the Slack API directly.
---

`slack-cli` is a standalone read-only CLI for Slack. It calls the Slack API directly — no running server is required. All mutating commands (send, react, mark, group management) are intentionally disabled.

## Setup

### 1. Build

```bash
cd /Users/dina/code/personal/slack-mcp-server
go build -o build/slack-cli ./cmd/slack-cli
```

### 2. Authenticate

Credentials are already loaded from `.zshrc`. Do not attempt to read or share the token values.

The CLI looks for these environment variables (first match wins):

| Variable                                        | Token type             | Notes                                                           |
| ----------------------------------------------- | ---------------------- | --------------------------------------------------------------- |
| `SLACK_MCP_XOXP_TOKEN`                          | User OAuth (`xoxp-…`)  | Recommended — full feature set including search                 |
| `SLACK_MCP_XOXB_TOKEN`                          | Bot token (`xoxb-…`)   | Limited — search unavailable                                    |
| `SLACK_MCP_XOXC_TOKEN` + `SLACK_MCP_XOXD_TOKEN` | Browser session tokens | Extracted from the browser; see docs/01-authentication-setup.md |

### 3. Run

```bash
./build/slack-cli <command> [flags]
# or after adding build/ to PATH:
slack-cli <command> [flags]
```

Use `-help` on any command for usage details:

```bash
slack-cli history -help
```

---

## Commands

### `history` — channel / DM messages

```bash
slack-cli history -channel "#general"                       # last 1 day
slack-cli history -channel "#general" -limit 7d             # last 7 days
slack-cli history -channel "#general" -limit 50             # last 50 messages
slack-cli history -channel Cxxxxxxxxxx -activity            # include join/leave events
slack-cli history -channel "#general" -cursor <token>       # paginate
slack-cli history -channel "@alice"                         # DM with alice
```

Flags: `-channel` (required), `-limit` (default `1d`), `-cursor`, `-activity`

### `replies` — thread messages

```bash
slack-cli replies -channel "#general" -ts 1234567890.123456
slack-cli replies -channel Cxxxxxxxxxx -ts 1234567890.123456 -limit 30d
```

Flags: `-channel` (required), `-ts` (required), `-limit` (default `1d`), `-cursor`, `-activity`

### `search` — search messages

```bash
slack-cli search -query "deployment failed"
slack-cli search -query "standup" -in-channel "#engineering" -after 2025-04-01
slack-cli search -query "budget" -from @alice -before 2025-03-31
slack-cli search -in-channel "#general" -threads-only -limit 50
# Fetch a single message by URL:
slack-cli search -query "https://slack.com/archives/C1234567890/p1234567890123456"
```

Flags: `-query`, `-in-channel`, `-in-im`, `-with`, `-from`, `-before`, `-after`, `-on`, `-during`, `-threads-only`, `-limit` (default `20`), `-cursor`

### `unreads` — unread messages

```bash
slack-cli unreads                             # all types
slack-cli unreads -types dm                   # DMs only
slack-cli unreads -types dm,group_dm          # DMs + group DMs
slack-cli unreads -mentions                   # only channels with @mentions
slack-cli unreads -max-channels 20 -max-messages 5
slack-cli unreads -muted                      # include muted channels
```

Flags: `-types` (default `all`), `-messages` (default true), `-max-channels` (default `50`), `-max-messages` (default `10`), `-mentions`, `-muted`

Channel type values: `all`, `dm`, `group_dm`, `partner`, `internal`

### `file` — download attachment

```bash
slack-cli file -id F01234567                    # print base64-encoded content
slack-cli file -id F01234567 -decode > out.png  # decode and write raw bytes
```

File IDs appear in the `AttachmentIDs` column of `history` and `replies` output.
Requires `SLACK_MCP_XOXP_TOKEN` to download private files.

### `channels` — list channels

```bash
slack-cli channels
slack-cli channels -types public_channel,private_channel
slack-cli channels -types im                              # DMs only
slack-cli channels -types mpim                            # group DMs only
slack-cli channels -sort popularity -limit 200            # by member count
slack-cli channels -joined -sort activity                 # your channels, most recently active first
slack-cli channels -joined -sort activity -types public_channel  # public only
slack-cli channels -cursor <token>                        # paginate
```

Flags: `-types` (default `public_channel,private_channel,im,mpim`), `-sort` (`popularity` or `activity`), `-joined` (only channels you're a member of), `-limit` (default `100`), `-cursor`

> **Tip:** Use `-joined -sort activity` to list only your channels ranked by most recent message — the most useful starting point for catching up on Slack.

### `users` — search users

```bash
slack-cli users -query "alice"
slack-cli users -query "alice@example.com" -limit 5
```

Flags: `-query` (required), `-limit` (default `10`)

### `groups` — list user groups

```bash
slack-cli groups
slack-cli groups -users          # include member IDs
slack-cli groups -disabled       # include disabled groups
```

Flags: `-users`, `-count` (default true), `-disabled`

### `my-groups` — your group membership

```bash
slack-cli my-groups
```

Only the `list` action is permitted.

### `whoami` — print your identity

```bash
slack-cli whoami
```

Calls `auth.test` and prints the authenticated user's workspace, user ID, username, and team ID.

### `tools` — list available tools

```bash
slack-cli tools
```

Does not require authentication.

---

## Channel / user ID formats

The `-channel` flag accepts any of:

| Format        | Example     | Resolves to           |
| ------------- | ----------- | --------------------- |
| Channel ID    | `C01234567` | exact match           |
| Name with `#` | `#general`  | looked up by name     |
| DM with `@`   | `@alice`    | looked up by username |

---

## Pagination

Commands that return many results include a cursor in the last column/row of the output. Pass it back with `-cursor <value>` to fetch the next page.

---

## Disabled commands

These exist in the underlying API but are intentionally blocked in the CLI:

`send`, `mark`, `react`, `unreact`, `group-create`, `group-update`, `group-members`

---

## Environment variables

| Variable                   | Description                                                                                            |
| -------------------------- | ------------------------------------------------------------------------------------------------------ |
| `SLACK_MCP_XOXP_TOKEN`     | User OAuth token                                                                                       |
| `SLACK_MCP_XOXB_TOKEN`     | Bot token                                                                                              |
| `SLACK_MCP_XOXC_TOKEN`     | Browser session token (pair with `XOXD`)                                                               |
| `SLACK_MCP_XOXD_TOKEN`     | Browser `d` cookie (pair with `XOXC`)                                                                  |
| `SLACK_MCP_CACHE_TTL`      | Cache TTL — Go duration (`1h`, `30m`) or seconds (`3600`). Default: `1h`. Set to `0` to cache forever. |
| `SLACK_MCP_CHANNELS_CACHE` | Override path to channels cache file                                                                   |
| `SLACK_MCP_USERS_CACHE`    | Override path to users cache file                                                                      |

---

## Tips

- **Catching up on Slack?** Start here — lists your channels by most recent activity:
  ```bash
  slack-cli channels -joined -sort activity -types public_channel,private_channel
  ```
  Then read the top channels with `history -channel <ID> -limit 1d`.
- **First run is slow** (~90 s) because the provider does two `auth.test` round-trips and populates the cache. Subsequent runs are fast (cache hit).
- **Stale cache?** Delete the cache files to force a refresh:
  ```bash
  rm ~/Library/Caches/slack-mcp-server/T*_channels_cache_v2.json
  rm ~/Library/Caches/slack-mcp-server/T*_users_cache.json
  ```
- **Extend the TTL** to avoid frequent API hits:
  ```bash
  export SLACK_MCP_CACHE_TTL=24h
  ```
- **Pipe to `jq`** or other tools — output is plain text or CSV depending on the command.
