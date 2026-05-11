# slack-cli

`slack-cli` is a standalone command-line tool for reading your Slack workspace.
It calls the Slack API directly — no running `slack-mcp-server` instance required.

---

## Building

```bash
# From the repository root
go build -o build/slack-cli ./cmd/slack-cli

# Or use the Makefile target (if present)
make build
```

The binary is statically linked and has no runtime dependencies.

---

## Authentication

Set **one** of the following environment variables before running any command.

| Variable                                        | Token type                  | Notes                                                                                |
| ----------------------------------------------- | --------------------------- | ------------------------------------------------------------------------------------ |
| `SLACK_MCP_XOXP_TOKEN`                          | User OAuth token (`xoxp-…`) | Recommended — full feature set including search                                      |
| `SLACK_MCP_XOXB_TOKEN`                          | Bot token (`xoxb-…`)        | Limited — search is unavailable with bot tokens                                      |
| `SLACK_MCP_XOXC_TOKEN` + `SLACK_MCP_XOXD_TOKEN` | Browser session tokens      | See [01-authentication-setup.md](01-authentication-setup.md) for how to extract them |

When multiple variables are set, priority is `xoxp` > `xoxb` > `xoxc/xoxd`.

```bash
export SLACK_MCP_XOXP_TOKEN=xoxp-...
```

---

## Commands

Run `slack-cli <command> -help` for full flags on any command.

### `history` — fetch channel/DM messages

```bash
slack-cli history -channel "#general"
slack-cli history -channel C01234567 -limit 7d
slack-cli history -channel "@alice" -limit 50 -cursor <next_cursor>
```

| Flag        | Default      | Description                                                    |
| ----------- | ------------ | -------------------------------------------------------------- |
| `-channel`  | *(required)* | Channel ID (`Cxxxxxxxxxx`), name (`#general`), or DM (`@user`) |
| `-limit`    | `1d`         | Time range (`1d`, `7d`, `30d`) or message count (`50`)         |
| `-cursor`   |              | Pagination cursor from a previous response                     |
| `-activity` | false        | Include join/leave activity messages                           |

### `replies` — fetch a thread

```bash
slack-cli replies -channel "#engineering" -ts 1712345678.123456
```

| Flag        | Default      | Description                                   |
| ----------- | ------------ | --------------------------------------------- |
| `-channel`  | *(required)* | Channel ID or name                            |
| `-ts`       | *(required)* | Thread parent timestamp (`1234567890.123456`) |
| `-limit`    | `1d`         | Time range or message count                   |
| `-cursor`   |              | Pagination cursor                             |
| `-activity` | false        | Include activity messages                     |

### `search` — search messages

```bash
slack-cli search -query "deployment failed"
slack-cli search -query "standup" -in-channel "#general" -after 2024-01-01
slack-cli search -from "@alice" -limit 50
```

| Flag                         | Description                                         |
| ---------------------------- | --------------------------------------------------- |
| `-query`                     | Full-text search query or a Slack message URL       |
| `-in-channel`                | Restrict to a channel ID or name                    |
| `-in-im`                     | Restrict to a DM or group DM                        |
| `-with`                      | Threads/DMs with this user (`@name` or ID)          |
| `-from`                      | Messages from this user                             |
| `-before` / `-after` / `-on` | Date filters (`YYYY-MM-DD` or `yesterday`, `today`) |
| `-during`                    | Period filter (`this week`, `July`, etc.)           |
| `-threads-only`              | Only include thread messages                        |
| `-limit`                     | Max results, 1–100 (default `20`)                   |
| `-cursor`                    | Pagination cursor                                   |

### `unreads` — unread messages

```bash
slack-cli unreads
slack-cli unreads -types dm -mentions
```

| Flag            | Default | Description                                     |
| --------------- | ------- | ----------------------------------------------- |
| `-types`        | `all`   | `all`, `dm`, `group_dm`, `partner`, `internal`  |
| `-messages`     | true    | Include message text (not just channel summary) |
| `-max-channels` | `50`    | Max channels to check                           |
| `-max-messages` | `10`    | Max messages per channel                        |
| `-mentions`     | false   | Only channels with `@mentions`                  |
| `-muted`        | false   | Include muted channels                          |

### `file` — download an attachment

```bash
# Print base64-encoded content
slack-cli file -id F01234567

# Decode and write raw bytes (e.g. pipe to a file)
slack-cli file -id F01234567 -decode > image.png
```

File IDs appear in the `AttachmentIDs` column of `history` and `replies` output.
Requires `SLACK_MCP_XOXP_TOKEN` (user token) to download private files.

### `channels` — list channels

```bash
slack-cli channels
slack-cli channels -types public_channel -limit 200 -sort popularity
slack-cli channels -types im -limit 999               # use 999 if you have many DMs
slack-cli channels -joined -sort activity             # your channels, most recently active first
slack-cli channels -joined -sort activity -types public_channel  # public only
```

| Flag      | Default                                  | Description                                                           |
| --------- | ---------------------------------------- | --------------------------------------------------------------------- |
| `-types`  | `public_channel,private_channel,im,mpim` | Comma-separated channel types                                         |
| `-sort`   |                                          | `popularity` (by member count) or `activity` (by most recent message) |
| `-joined` | false                                    | Only return channels you are a member of                              |
| `-limit`  | `100`                                    | Max results (1–999)                                                   |
| `-cursor` |                                          | Pagination cursor                                                     |

> **Tip:** Use `-joined -sort activity` to list only your channels ranked by most recent message — the best starting point for catching up on Slack. If you have more than 100 DMs, use `-limit 999` to get all of them in one call.

### `users` — search users

```bash
slack-cli users -query "alice"
slack-cli users -query "alice@example.com" -limit 5
```

### `groups` — list user groups

```bash
slack-cli groups
slack-cli groups -users -disabled
```

| Flag        | Default | Description             |
| ----------- | ------- | ----------------------- |
| `-users`    | false   | Include member user IDs |
| `-count`    | true    | Include member counts   |
| `-disabled` | false   | Include disabled groups |

### `my-groups` — your group membership

```bash
slack-cli my-groups
```

Only the `list` action is permitted; `join` and `leave` are disabled.

### `tools` — list available tools

```bash
slack-cli tools
```

Prints all supported tool names and descriptions. Does not require authentication.

### `whoami` — print your identity

```bash
slack-cli whoami
```

Calls `auth.test` and prints the authenticated user's workspace, user ID, username, and team ID. Useful to confirm which account the configured token belongs to.

---

## Disabled (mutating) commands

The following commands are intentionally disabled to keep the CLI read-only:

| Command                                           | Reason                       |
| ------------------------------------------------- | ---------------------------- |
| `send`                                            | Posts a message to Slack     |
| `mark`                                            | Marks a channel as read      |
| `react` / `unreact`                               | Adds/removes emoji reactions |
| `group-create` / `group-update` / `group-members` | Modifies user groups         |

---

## Exit codes

| Code | Meaning                           |
| ---- | --------------------------------- |
| `0`  | Success                           |
| `1`  | Error (message printed to stderr) |

---

## Scenarios

Real-world workflows you can run end-to-end.

### 1 · Catch up on all your DMs

List every 1:1 DM (you may have more than the default 100):

```bash
slack-cli channels -types im -limit 999
```

Then read a specific conversation by its channel ID:

```bash
slack-cli history -channel D08SFRE4XEV -limit 1d
```

---

### 2 · Find all recent conversations with a colleague

Search every channel and DM for threads involving a specific person:

```bash
slack-cli search -with "@alice" -limit 50
```

Or see every message they sent this week:

```bash
slack-cli search -from "@alice" -during "this week" -limit 50
```

---

### 3 · Morning catch-up — unread @mentions only

Skip the noise; surface only channels where you were mentioned:

```bash
slack-cli unreads -mentions
```

Scope to DMs only:

```bash
slack-cli unreads -types dm -max-channels 999
```

---

### 4 · Search a topic across a specific channel

```bash
slack-cli search -query "kubernetes" -in-channel "#infrastructure" -after 2024-01-01
```

Combine date and sender filters:

```bash
slack-cli search -query "incident" -from "@on-call-bot" -during "this week"
```

---

### 5 · Read a full thread (history → replies pipeline)

```bash
# Step 1: get recent messages and note a ThreadTs value from a row
slack-cli history -channel "#engineering" -limit 50

# Step 2: fetch the full thread
slack-cli replies -channel "#engineering" -ts 1712345678.123456
```

---

### 6 · Browse a busy channel by time window

Use a date range instead of a message count to avoid cursor confusion:

```bash
slack-cli history -channel "#general" -limit 7d
```

Paginate using the cursor from the last row of the previous response:

```bash
slack-cli history -channel "#general" -limit 7d -cursor <cursor_value>
```

---

### 7 · Find and download a shared file

```bash
# Step 1: find the message containing the file
slack-cli search -query "Q4 report" -in-channel "#finance"

# Step 2: grab the file ID from the AttachmentIDs column, then download
slack-cli file -id F09876543 -decode > q4-report.pdf
```

---

### 8 · Audit user group membership

```bash
# All groups with member counts
slack-cli groups

# Include member user IDs
slack-cli groups -users

# Groups you belong to
slack-cli my-groups
```

---

### 9 · Find channels sorted by activity or popularity

```bash
# Your channels ranked by most recent message (best for catching up)
slack-cli channels -joined -sort activity

# Public channels only, sorted by activity
slack-cli channels -joined -sort activity -types public_channel

# Top public channels by member count
slack-cli channels -types public_channel -sort popularity -limit 20

# All group DMs you're in
slack-cli channels -types mpim -limit 999
```

> **Tip:** Pipe the output to `history` to read the most recently active channels in sequence:
> ```bash
> slack-cli channels -joined -sort activity -types public_channel | \
>   python3 -c "import csv,sys; r=csv.reader(sys.stdin); next(r); [print(row[0]) for row in r]" | \
>   head -5 | xargs -I{} slack-cli history -channel {} -limit 1d
> ```

---

### 10 · Look up a person's Slack user ID

Useful when you need an ID for other commands:

```bash
slack-cli search -from "@alice" -limit 1
# The UserID column contains their Slack user ID (e.g. U07MHTM8XXX)
```

---

## Examples

```bash
# Last day of messages in #releases
export SLACK_MCP_XOXP_TOKEN=xoxp-...
slack-cli history -channel "#releases"

# All DMs mentioning you in the last week
slack-cli unreads -types dm -mentions

# Find a message and download an attached image
slack-cli search -query "Q4 report" -in-channel "#finance"
slack-cli file -id F09876543 -decode > q4-report.pdf

# Paginate through a busy channel
CURSOR=$(slack-cli history -channel "#general" -limit 100 | tail -1 | cut -d, -f6)
slack-cli history -channel "#general" -limit 100 -cursor "$CURSOR"
```
