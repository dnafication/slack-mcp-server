// slack-cli is a standalone command-line interface for Slack workspaces.
// It calls the Slack API directly — no running slack-mcp-server is required.
//
// Usage:
//
//	slack-cli <command> [flags]
//
// See docs/04-slack-cli.md for full documentation.
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/korotovsky/slack-mcp-server/pkg/handler"
	"github.com/korotovsky/slack-mcp-server/pkg/provider"
	"github.com/korotovsky/slack-mcp-server/pkg/tracker"
	"github.com/mark3labs/mcp-go/mcp"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// --------------------------------------------------------------------------
// caller
// --------------------------------------------------------------------------

// caller is the interface used by all command implementations.
type caller interface {
	invoke(ctx context.Context, toolName string, arguments map[string]any) *mcp.CallToolResult
}

// --------------------------------------------------------------------------
// directCaller
// --------------------------------------------------------------------------

type directCaller struct {
	conv   *handler.ConversationsHandler
	chans  *handler.ChannelsHandler
	groups *handler.UsergroupsHandler
}

func (d *directCaller) invoke(ctx context.Context, toolName string, arguments map[string]any) *mcp.CallToolResult {
	req := mcp.CallToolRequest{}
	req.Params.Name = toolName
	req.Params.Arguments = arguments

	var (
		result *mcp.CallToolResult
		err    error
	)

	switch toolName {
	case "conversations_history":
		result, err = d.conv.ConversationsHistoryHandler(ctx, req)
	case "conversations_replies":
		result, err = d.conv.ConversationsRepliesHandler(ctx, req)
	case "conversations_add_message":
		result, err = d.conv.ConversationsAddMessageHandler(ctx, req)
	case "conversations_search_messages":
		result, err = d.conv.ConversationsSearchHandler(ctx, req)
	case "conversations_unreads":
		result, err = d.conv.ConversationsUnreadsHandler(ctx, req)
	case "conversations_mark":
		result, err = d.conv.ConversationsMarkHandler(ctx, req)
	case "reactions_add":
		result, err = d.conv.ReactionsAddHandler(ctx, req)
	case "reactions_remove":
		result, err = d.conv.ReactionsRemoveHandler(ctx, req)
	case "users_search":
		result, err = d.conv.UsersSearchHandler(ctx, req)
	case "attachment_get_data":
		result, err = d.conv.FilesGetHandler(ctx, req)
	case "channels_list":
		result, err = d.chans.ChannelsHandler(ctx, req)
	case "usergroups_list":
		result, err = d.groups.UsergroupsListHandler(ctx, req)
	case "usergroups_me":
		result, err = d.groups.UsergroupsMeHandler(ctx, req)
	case "usergroups_create":
		result, err = d.groups.UsergroupsCreateHandler(ctx, req)
	case "usergroups_update":
		result, err = d.groups.UsergroupsUpdateHandler(ctx, req)
	case "usergroups_users_update":
		result, err = d.groups.UsergroupsUsersUpdateHandler(ctx, req)
	case "whoami":
		result, err = d.conv.WhoamiHandler(ctx, req)
	default:
		fatal("unknown tool: %s", toolName)
	}

	if err != nil {
		fatal("tool %q failed: %v", toolName, err)
	}
	return result
}

var directToolList = []struct{ name, desc string }{
	{"conversations_history", "Fetch message history from a channel or DM"},
	{"conversations_replies", "Fetch replies in a thread"},
	{"conversations_add_message", "Post a message to a channel or thread"},
	{"conversations_search_messages", "Search messages across channels"},
	{"conversations_unreads", "Get unread messages across all channels"},
	{"conversations_mark", "Mark a channel as read"},
	{"reactions_add", "Add an emoji reaction to a message"},
	{"reactions_remove", "Remove an emoji reaction from a message"},
	{"users_search", "Search users by name or email"},
	{"attachment_get_data", "Download a file attachment by ID"},
	{"channels_list", "List channels in the workspace"},
	{"usergroups_list", "List all user groups"},
	{"usergroups_me", "List user groups you belong to"},
	{"usergroups_create", "Create a new user group"},
	{"usergroups_update", "Update a user group's metadata"},
	{"usergroups_users_update", "Replace all members of a user group"},
	{"whoami", "Print authenticated user identity (user ID, name, team)"},
}

func (d *directCaller) listTools(_ context.Context) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "TOOL\tDESCRIPTION")
	fmt.Fprintln(w, "────\t───────────")
	for _, t := range directToolList {
		fmt.Fprintf(w, "%s\t%s\n", t.name, t.desc)
	}
	w.Flush()
}

// newDirectCaller builds a directCaller by initialising the provider and
// warming the users/channels caches before returning.
//
// Cache warming uses its own 5-minute context so that slow provider
// initialisation (double AuthTest over a uTLS transport) doesn't exhaust
// the caller's command context before the first API call.
func newDirectCaller(cmdCtx context.Context) *directCaller {
	logger := newCLILogger()
	p := provider.New("stdio", logger)

	// Use a dedicated context for warming — provider.New itself can take
	// 60-90s due to two AuthTest round-trips, leaving the caller's ctx
	// with little or no budget before the rate-limiter's first Wait().
	warmCtx, warmCancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer warmCancel()

	// Warm both caches in parallel — same pattern as the server's stdio mode.
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		if err := p.RefreshUsers(warmCtx); err != nil {
			fatal("warming users cache: %v", err)
		}
	}()

	go func() {
		defer wg.Done()
		if err := p.RefreshChannels(warmCtx); err != nil {
			fatal("warming channels cache: %v", err)
		}
	}()

	wg.Wait()

	return &directCaller{
		conv:   handler.NewConversationsHandler(p, logger),
		chans:  handler.NewChannelsHandler(p, logger),
		groups: handler.NewUsergroupsHandler(p, logger),
	}
}

// newCLILogger returns a zap logger that writes only warnings and above to
// stderr, suppressing informational provider startup messages.
func newCLILogger() *zap.Logger {
	cfg := zap.NewProductionConfig()
	cfg.Level = zap.NewAtomicLevelAt(zapcore.WarnLevel)
	cfg.DisableCaller = true
	cfg.DisableStacktrace = true
	cfg.OutputPaths = []string{"stderr"}
	cfg.ErrorOutputPaths = []string{"stderr"}
	logger, err := cfg.Build()
	if err != nil {
		panic(err)
	}
	return logger
}

// --------------------------------------------------------------------------
// CLI wiring
// --------------------------------------------------------------------------

func main() {
	flag.Usage = globalUsage
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		globalUsage()
		os.Exit(1)
	}

	cmd := args[0]
	rest := args[1:]

	// report does not need auth — handle before tracker init and newDirectCaller.
	if cmd == "report" {
		runReport(rest)
		return
	}

	// Initialise API call tracker (no-op unless SLACK_MCP_METRICS=1).
	tracker.Init(strings.Join(os.Args[1:], " "))
	defer tracker.Close()

	// Allow "-help" / "--help" / "-h" on subcommands without needing auth.
	if isHelpRequest(rest) {
		dispatch(cmd, rest, nil, context.Background())
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// tools prints a hardcoded list — no auth or cache warming needed.
	if cmd == "tools" {
		(&directCaller{}).listTools(ctx)
		return
	}

	cl := newDirectCaller(ctx)
	dispatch(cmd, rest, cl, ctx)
}

func isHelpRequest(args []string) bool {
	for _, a := range args {
		if a == "-help" || a == "--help" || a == "-h" {
			return true
		}
	}
	return false
}

// disabledMutating is the set of commands disabled at the CLI level because they
// write to or modify Slack state. The MCP server supports them, but the CLI is
// intentionally kept read-only so it can be used safely without side-effects.
// To re-enable a command, remove it from this map and restore its case below.
var disabledMutating = map[string]string{
	"send":          "posts a message — writing to Slack is disabled in the CLI",
	"react":         "adds an emoji reaction — writing to Slack is disabled in the CLI",
	"unreact":       "removes an emoji reaction — writing to Slack is disabled in the CLI",
	"mark":          "marks a channel as read — mutates read-state in Slack, disabled in the CLI",
	"group-create":  "creates a user group — writing to Slack is disabled in the CLI",
	"group-update":  "updates a user group — writing to Slack is disabled in the CLI",
	"group-members": "replaces a user group's member list — writing to Slack is disabled in the CLI",
}

func dispatch(cmd string, rest []string, cl caller, ctx context.Context) {
	// Block all mutating commands before doing anything else.
	if reason, disabled := disabledMutating[cmd]; disabled {
		fmt.Fprintf(os.Stderr, "slack-cli: command %q is disabled: %s\n", cmd, reason)
		os.Exit(1)
	}

	switch cmd {
	// ── conversations ─────────────────────────────────────────────────────
	case "history":
		runHistory(ctx, cl, rest)
	case "replies":
		runReplies(ctx, cl, rest)
	// send → disabled (mutating), kept here as a comment so the case is not silently lost
	case "search":
		runSearch(ctx, cl, rest)
	case "unreads":
		runUnreads(ctx, cl, rest)
	// mark → disabled (mutating)
	// ── reactions ─────────────────────────────────────────────────────────
	// react / unreact → disabled (mutating)
	// ── files ─────────────────────────────────────────────────────────────
	case "file":
		runFile(ctx, cl, rest)
	// ── channels ──────────────────────────────────────────────────────────
	case "channels":
		runChannels(ctx, cl, rest)
	// ── users ─────────────────────────────────────────────────────────────
	case "users":
		runUsers(ctx, cl, rest)
	// ── user groups ───────────────────────────────────────────────────────
	case "groups":
		runGroups(ctx, cl, rest)
	case "my-groups":
		// Only the "list" action is permitted; "join" and "leave" mutate group
		// membership and are blocked here at the CLI level.
		runMyGroups(ctx, cl, rest)
	// group-create / group-update / group-members → disabled (mutating)
	// ── meta ──────────────────────────────────────────────────────────────
	case "tools":
		runListTools(ctx, cl)
	case "whoami":
		runWhoami(ctx, cl, rest)
	case "report":
		runReport(rest)
	case "help", "--help", "-h":
		globalUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		globalUsage()
		os.Exit(1)
	}
}

// --------------------------------------------------------------------------
// Command implementations
// --------------------------------------------------------------------------

func runHistory(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("history", flag.ExitOnError)
	channelID := fs.String("channel", "", "Channel ID or name (#general, @user, Cxxxxxxxxxx) [required]")
	limit := fs.String("limit", "1d", "Time range (1d, 1w, 30d) or message count (50)")
	cursor := fs.String("cursor", "", "Pagination cursor from previous response")
	includeActivity := fs.Bool("activity", false, "Include join/leave activity messages")
	fs.Usage = cmdUsage(fs, "history -channel <id> [-limit 1d] [-cursor ...] [-activity]",
		"Fetch messages from a channel or DM.")
	must(fs.Parse(args))
	requireFlag(fs, "channel", *channelID)

	call(ctx, cl, "conversations_history", args2map(
		"channel_id", *channelID,
		"limit", *limit,
		"cursor", *cursor,
		"include_activity_messages", *includeActivity,
	))
}

func runReplies(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("replies", flag.ExitOnError)
	channelID := fs.String("channel", "", "Channel ID or name [required]")
	threadTS := fs.String("ts", "", "Thread timestamp (1234567890.123456) [required]")
	limit := fs.String("limit", "1d", "Time range or message count")
	cursor := fs.String("cursor", "", "Pagination cursor")
	includeActivity := fs.Bool("activity", false, "Include activity messages")
	fs.Usage = cmdUsage(fs, "replies -channel <id> -ts <thread_ts> [-limit 1d] [-cursor ...]",
		"Fetch replies in a thread.")
	must(fs.Parse(args))
	requireFlag(fs, "channel", *channelID)
	requireFlag(fs, "ts", *threadTS)

	call(ctx, cl, "conversations_replies", args2map(
		"channel_id", *channelID,
		"thread_ts", *threadTS,
		"limit", *limit,
		"cursor", *cursor,
		"include_activity_messages", *includeActivity,
	))
}

func runSend(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("send", flag.ExitOnError)
	channelID := fs.String("channel", "", "Channel ID or name [required]")
	text := fs.String("text", "", "Message text [required]")
	threadTS := fs.String("ts", "", "Thread timestamp (reply to thread)")
	contentType := fs.String("content-type", "text/markdown", "Content type: text/markdown or text/plain")
	fs.Usage = cmdUsage(fs, "send -channel <id> -text <message> [-ts <thread_ts>] [-content-type text/markdown]",
		"Post a message to a channel or thread.")
	must(fs.Parse(args))
	requireFlag(fs, "channel", *channelID)
	requireFlag(fs, "text", *text)

	call(ctx, cl, "conversations_add_message", args2map(
		"channel_id", *channelID,
		"text", *text,
		"thread_ts", *threadTS,
		"content_type", *contentType,
	))
}

func runSearch(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("search", flag.ExitOnError)
	query := fs.String("query", "", "Search query or Slack message URL")
	inChannel := fs.String("in-channel", "", "Filter by channel ID or name")
	inIM := fs.String("in-im", "", "Filter by DM or MPIM ID or name")
	withUser := fs.String("with", "", "Filter threads/DMs with user ID or @name")
	fromUser := fs.String("from", "", "Filter messages from user ID or @name")
	before := fs.String("before", "", "Filter before date (YYYY-MM-DD or 'yesterday')")
	after := fs.String("after", "", "Filter after date (YYYY-MM-DD or 'today')")
	on := fs.String("on", "", "Filter on exact date (YYYY-MM-DD)")
	during := fs.String("during", "", "Filter during period (e.g. 'July', 'this week')")
	threadsOnly := fs.Bool("threads-only", false, "Only include thread messages")
	limit := fs.Int("limit", 20, "Max results (1-100)")
	cursor := fs.String("cursor", "", "Pagination cursor")
	fs.Usage = cmdUsage(fs, "search [-query <text>] [-in-channel <id>] [-from <user>] [-before <date>] ...",
		"Search messages across channels.")
	must(fs.Parse(args))

	call(ctx, cl, "conversations_search_messages", args2map(
		"search_query", *query,
		"filter_in_channel", *inChannel,
		"filter_in_im_or_mpim", *inIM,
		"filter_users_with", *withUser,
		"filter_users_from", *fromUser,
		"filter_date_before", *before,
		"filter_date_after", *after,
		"filter_date_on", *on,
		"filter_date_during", *during,
		"filter_threads_only", *threadsOnly,
		"limit", float64(*limit),
		"cursor", *cursor,
	))
}

func runUnreads(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("unreads", flag.ExitOnError)
	includeMessages := fs.Bool("messages", true, "Include actual messages (not just summary)")
	channelTypes := fs.String("types", "all", "Channel types: all, dm, group_dm, partner, internal")
	maxChannels := fs.Int("max-channels", 50, "Max channels to check")
	maxMessages := fs.Int("max-messages", 10, "Max messages per channel")
	mentionsOnly := fs.Bool("mentions", false, "Only channels with @mentions")
	includeMuted := fs.Bool("muted", false, "Include muted channels")
	fs.Usage = cmdUsage(fs, "unreads [-types all] [-messages] [-max-channels 50] [-mentions]",
		"Get unread messages across all channels.")
	must(fs.Parse(args))

	call(ctx, cl, "conversations_unreads", args2map(
		"include_messages", *includeMessages,
		"channel_types", *channelTypes,
		"max_channels", float64(*maxChannels),
		"max_messages_per_channel", float64(*maxMessages),
		"mentions_only", *mentionsOnly,
		"include_muted", *includeMuted,
	))
}

func runMark(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("mark", flag.ExitOnError)
	channelID := fs.String("channel", "", "Channel ID or name [required]")
	ts := fs.String("ts", "", "Mark as read up to this timestamp (default: all)")
	fs.Usage = cmdUsage(fs, "mark -channel <id> [-ts <timestamp>]",
		"Mark a channel or DM as read.")
	must(fs.Parse(args))
	requireFlag(fs, "channel", *channelID)

	call(ctx, cl, "conversations_mark", args2map(
		"channel_id", *channelID,
		"ts", *ts,
	))
}

func runReact(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("react", flag.ExitOnError)
	channelID := fs.String("channel", "", "Channel ID or name [required]")
	ts := fs.String("ts", "", "Message timestamp [required]")
	emoji := fs.String("emoji", "", "Emoji name without colons, e.g. thumbsup [required]")
	fs.Usage = cmdUsage(fs, "react -channel <id> -ts <timestamp> -emoji <name>",
		"Add an emoji reaction to a message.")
	must(fs.Parse(args))
	requireFlag(fs, "channel", *channelID)
	requireFlag(fs, "ts", *ts)
	requireFlag(fs, "emoji", *emoji)

	call(ctx, cl, "reactions_add", args2map(
		"channel_id", *channelID,
		"timestamp", *ts,
		"emoji", *emoji,
	))
}

func runUnreact(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("unreact", flag.ExitOnError)
	channelID := fs.String("channel", "", "Channel ID or name [required]")
	ts := fs.String("ts", "", "Message timestamp [required]")
	emoji := fs.String("emoji", "", "Emoji name without colons [required]")
	fs.Usage = cmdUsage(fs, "unreact -channel <id> -ts <timestamp> -emoji <name>",
		"Remove an emoji reaction from a message.")
	must(fs.Parse(args))
	requireFlag(fs, "channel", *channelID)
	requireFlag(fs, "ts", *ts)
	requireFlag(fs, "emoji", *emoji)

	call(ctx, cl, "reactions_remove", args2map(
		"channel_id", *channelID,
		"timestamp", *ts,
		"emoji", *emoji,
	))
}

func runFile(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("file", flag.ExitOnError)
	fileID := fs.String("id", "", "File ID (Fxxxxxxxxxx) [required]")
	decode := fs.Bool("decode", false, "Base64-decode binary content and write to stdout")
	fs.Usage = cmdUsage(fs, "file -id <Fxxxxxxxxxx> [-decode]",
		"Download an attachment by file ID (max 5 MB).\n\nFile IDs appear in the attachmentIDs column of 'history' and 'replies' output.\nRequires SLACK_MCP_XOXP_TOKEN (user token) to download private files.")
	must(fs.Parse(args))
	requireFlag(fs, "id", *fileID)

	result := callRaw(ctx, cl, "attachment_get_data", args2map("file_id", *fileID))
	if *decode {
		printDecoded(result)
	} else {
		printResult(result)
	}
}

func runChannels(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("channels", flag.ExitOnError)
	types := fs.String("types", "public_channel,private_channel,im,mpim",
		"Comma-separated types: public_channel, private_channel, im, mpim")
	sort := fs.String("sort", "", "Sort order: popularity, activity")
	limit := fs.Int("limit", 100, "Max results (1-999)")
	cursor := fs.String("cursor", "", "Pagination cursor")
	joined := fs.Bool("joined", false, "Only list channels you are a member of")
	fs.Usage = cmdUsage(fs, "channels [-types public_channel,private_channel] [-sort popularity] [-joined] [-limit 100]",
		"List channels.\n\nSort options: 'popularity' (by member count), 'activity' (by most recent message).\nUse -joined to restrict results to channels you are a member of.")
	must(fs.Parse(args))

	call(ctx, cl, "channels_list", args2map(
		"channel_types", *types,
		"sort", *sort,
		"limit", float64(*limit),
		"cursor", *cursor,
		"joined", *joined,
	))
}

func runUsers(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("users", flag.ExitOnError)
	query := fs.String("query", "", "Name, display name, email, or @username [required]")
	limit := fs.Int("limit", 10, "Max results (1-100)")
	fs.Usage = cmdUsage(fs, "users -query <search> [-limit 10]",
		"Search users by name or email.")
	must(fs.Parse(args))
	requireFlag(fs, "query", *query)

	call(ctx, cl, "users_search", args2map(
		"query", *query,
		"limit", float64(*limit),
	))
}

func runGroups(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("groups", flag.ExitOnError)
	includeUsers := fs.Bool("users", false, "Include user IDs in each group")
	includeCount := fs.Bool("count", true, "Include member counts")
	includeDisabled := fs.Bool("disabled", false, "Include disabled groups")
	fs.Usage = cmdUsage(fs, "groups [-users] [-disabled]",
		"List all user groups (mention groups).")
	must(fs.Parse(args))

	call(ctx, cl, "usergroups_list", args2map(
		"include_users", *includeUsers,
		"include_count", *includeCount,
		"include_disabled", *includeDisabled,
	))
}

func runMyGroups(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("my-groups", flag.ExitOnError)
	action := fs.String("action", "list", "Action: list [join and leave are disabled in the CLI]")
	groupID := fs.String("group", "", "Group ID (starts with S) — required for join/leave")
	fs.Usage = cmdUsage(fs, "my-groups [-action list]",
		"Show the user groups you belong to.\n\nNote: 'join' and 'leave' actions are disabled in the CLI to prevent mutations.")
	must(fs.Parse(args))
	requireFlag(fs, "action", *action)

	// Only the read-only "list" action is allowed at the CLI level.
	// "join" and "leave" mutate group membership and are intentionally blocked here.
	if *action != "list" {
		fmt.Fprintf(os.Stderr, "slack-cli: my-groups -action %q is disabled: only 'list' is permitted in the CLI\n", *action)
		os.Exit(1)
	}

	call(ctx, cl, "usergroups_me", args2map(
		"action", *action,
		"usergroup_id", *groupID,
	))
}

func runGroupCreate(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("group-create", flag.ExitOnError)
	name := fs.String("name", "", "Display name [required]")
	handle := fs.String("handle", "", "@mention handle (without @)")
	description := fs.String("desc", "", "Description")
	channels := fs.String("channels", "", "Comma-separated channel IDs")
	fs.Usage = cmdUsage(fs, "group-create -name <name> [-handle <handle>] [-desc <text>] [-channels <ids>]",
		"Create a new user group.")
	must(fs.Parse(args))
	requireFlag(fs, "name", *name)

	call(ctx, cl, "usergroups_create", args2map(
		"name", *name,
		"handle", *handle,
		"description", *description,
		"channels", *channels,
	))
}

func runGroupUpdate(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("group-update", flag.ExitOnError)
	groupID := fs.String("group", "", "Group ID (Sxxxxxxxxxx) [required]")
	name := fs.String("name", "", "New display name")
	handle := fs.String("handle", "", "New @mention handle")
	description := fs.String("desc", "", "New description")
	channels := fs.String("channels", "", "New default channel IDs (comma-separated)")
	fs.Usage = cmdUsage(fs, "group-update -group <Sxxxxxxx> [-name <name>] [-handle <h>] [-desc <text>]",
		"Update a user group's metadata.")
	must(fs.Parse(args))
	requireFlag(fs, "group", *groupID)

	call(ctx, cl, "usergroups_update", args2map(
		"usergroup_id", *groupID,
		"name", *name,
		"handle", *handle,
		"description", *description,
		"channels", *channels,
	))
}

func runGroupMembers(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("group-members", flag.ExitOnError)
	groupID := fs.String("group", "", "Group ID (Sxxxxxxxxxx) [required]")
	users := fs.String("users", "", "Comma-separated user IDs — REPLACES the full member list [required]")
	fs.Usage = cmdUsage(fs, "group-members -group <Sxxxxxxx> -users <U123,U456>",
		"Replace all members of a user group (destructive — omitted users are removed).")
	must(fs.Parse(args))
	requireFlag(fs, "group", *groupID)
	requireFlag(fs, "users", *users)

	call(ctx, cl, "usergroups_users_update", args2map(
		"usergroup_id", *groupID,
		"users", *users,
	))
}

func runListTools(ctx context.Context, cl caller) {
	if cl == nil {
		(&directCaller{}).listTools(ctx)
		return
	}
	cl.(*directCaller).listTools(ctx)
}

func runWhoami(ctx context.Context, cl caller, args []string) {
	fs := flag.NewFlagSet("whoami", flag.ExitOnError)
	fs.Usage = cmdUsage(fs, "whoami", "Print the authenticated user's identity.")
	must(fs.Parse(args))

	call(ctx, cl, "whoami", map[string]any{})
}

func runReport(args []string) {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	since := fs.String("since", "7d", "Only include calls from the last N days (e.g. 1d, 7d, 30d; 0 = all time)")
	output := fs.String("output", "slack-api-report.html", "Output HTML file path")
	fs.Usage = cmdUsage(fs, "report [-since 7d] [-output report.html]",
		"Generate an HTML report of Slack API calls recorded by SLACK_MCP_METRICS=1.")
	must(fs.Parse(args))

	metricsPath := tracker.MetricsPath()

	var sinceTime time.Time
	if *since != "0" && *since != "" {
		d, err := parseDaysDuration(*since)
		if err != nil {
			fmt.Fprintf(os.Stderr, "slack-cli: invalid -since value %q: %v\n", *since, err)
			os.Exit(1)
		}
		sinceTime = time.Now().Add(-d)
	}

	if err := tracker.GenerateReport(metricsPath, sinceTime, *output); err != nil {
		fmt.Fprintf(os.Stderr, "slack-cli: report: %v\n", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stderr, "Report written to: %s\n", *output)
}

// parseDaysDuration parses a duration string like "7d", "30d", "1d".
func parseDaysDuration(s string) (time.Duration, error) {
	if strings.HasSuffix(s, "d") {
		var days int
		_, err := fmt.Sscanf(strings.TrimSuffix(s, "d"), "%d", &days)
		if err != nil || days < 0 {
			return 0, fmt.Errorf("expected format like 7d")
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	return time.ParseDuration(s)
}

// call invokes a tool via the caller, prints the result, and exits on error.
func call(ctx context.Context, cl caller, toolName string, arguments map[string]any) {
	printResult(callRaw(ctx, cl, toolName, arguments))
}

// callRaw invokes a tool via the caller and returns the raw result.
func callRaw(ctx context.Context, cl caller, toolName string, arguments map[string]any) *mcp.CallToolResult {
	return cl.invoke(ctx, toolName, arguments)
}

// printResult extracts text content from an MCP result and writes it to stdout.
func printResult(result *mcp.CallToolResult) {
	if result == nil {
		return
	}

	if result.IsError {
		for _, item := range result.Content {
			if tc, ok := item.(mcp.TextContent); ok {
				fmt.Fprintln(os.Stderr, "Error:", tc.Text)
			}
		}
		os.Exit(1)
	}

	for _, item := range result.Content {
		switch v := item.(type) {
		case mcp.TextContent:
			fmt.Print(v.Text)
		default:
			// Fallback: JSON-encode unknown content types
			b, _ := json.MarshalIndent(v, "", "  ")
			fmt.Println(string(b))
		}
	}
}

// printDecoded base64-decodes the first text content and writes raw bytes to stdout.
// Used by the `file -decode` flag for binary attachments.
func printDecoded(result *mcp.CallToolResult) {
	if result == nil {
		return
	}
	if result.IsError {
		printResult(result)
		return
	}
	for _, item := range result.Content {
		if tc, ok := item.(mcp.TextContent); ok {
			// Try to locate a base64 block inside the text (between ``` markers).
			text := tc.Text
			if idx := strings.Index(text, "\n"); idx != -1 {
				// Multi-line: last block may be the base64 payload
				lines := strings.Split(strings.TrimSpace(text), "\n")
				for i := len(lines) - 1; i >= 0; i-- {
					b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(lines[i]))
					if err == nil && len(b) > 0 {
						os.Stdout.Write(b)
						return
					}
				}
			}
			// Fallback: attempt to decode entire text as base64
			b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
			if err == nil {
				os.Stdout.Write(b)
				return
			}
			// Not base64 — print as-is
			fmt.Print(text)
		}
	}
}

// --------------------------------------------------------------------------
// Argument helpers
// --------------------------------------------------------------------------

// args2map builds a map[string]any from alternating key, value pairs.
// Empty string values and false booleans are omitted to avoid polluting
// optional tool parameters.
func args2map(kvs ...any) map[string]any {
	if len(kvs)%2 != 0 {
		panic("args2map: odd number of arguments")
	}
	m := make(map[string]any, len(kvs)/2)
	for i := 0; i < len(kvs); i += 2 {
		k := kvs[i].(string)
		v := kvs[i+1]
		switch val := v.(type) {
		case string:
			if val != "" {
				m[k] = val
			}
		case bool:
			// Always include booleans — the server has explicit defaults.
			m[k] = val
		default:
			m[k] = val
		}
	}
	return m
}

// --------------------------------------------------------------------------
// Usage / error helpers
// --------------------------------------------------------------------------

func globalUsage() {
	fmt.Fprint(os.Stderr, `slack-cli — standalone Slack CLI

Usage:
  slack-cli <command> [flags]

Authentication (set one of):
  SLACK_MCP_XOXP_TOKEN                         User OAuth token  (recommended — full feature set)
  SLACK_MCP_XOXB_TOKEN                         Bot token         (limited — no search)
  SLACK_MCP_XOXC_TOKEN + SLACK_MCP_XOXD_TOKEN  Session tokens

Metrics:
  SLACK_MCP_METRICS=1                          Enable API call tracking (writes to ~/.cache/slack-mcp-server/api-calls.jsonl)

Commands:
  Conversations
    history        Fetch channel/DM message history
    replies        Fetch thread replies
    search         Search messages
    unreads        Get unread messages across channels
    [send]         DISABLED — posts a message
    [mark]         DISABLED — marks a channel as read

  Reactions
    [react]        DISABLED — adds an emoji reaction
    [unreact]      DISABLED — removes an emoji reaction

  Files
    file           Download an attachment by file ID

  Channels & Users
    channels       List channels
    users          Search users

  User Groups
    groups         List user groups
    my-groups      Show your group membership (list only; join/leave disabled)
    [group-create] DISABLED — creates a user group
    [group-update] DISABLED — updates a user group
    [group-members] DISABLED — replaces a user group's member list

  Meta
    tools          List all available tools
    whoami         Print authenticated user identity
    report         Generate HTML report of API calls (requires SLACK_MCP_METRICS=1)

Run 'slack-cli <command> -help' for command-specific flags.
See docs/04-slack-cli.md for full documentation.
`)
}

func cmdUsage(fs *flag.FlagSet, usage, description string) func() {
	return func() {
		fmt.Fprintf(os.Stderr, "Usage: slack-cli %s\n\n%s\n\nFlags:\n", usage, description)
		fs.PrintDefaults()
	}
}

func requireFlag(fs *flag.FlagSet, name, value string) {
	if value == "" {
		fmt.Fprintf(os.Stderr, "error: -%s is required\n\n", name)
		fs.Usage()
		os.Exit(1)
	}
}

func must(err error) {
	if err != nil {
		fatal("%v", err)
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "slack-cli: "+format+"\n", args...)
	os.Exit(1)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
