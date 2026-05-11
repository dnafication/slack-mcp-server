# Copilot Instructions for slack-mcp-server

## Project Overview

**slack-mcp-server** is a Model Context Protocol (MCP) server for Slack workspaces, written in Go. It provides two main components:

1. **slack-mcp-server**: MCP server supporting Stdio, SSE, and HTTP transports
2. **slack-cli**: Standalone CLI tool for querying Slack without running the MCP server

The project emphasizes stealth-mode operation (no extra permissions needed) alongside standard OAuth flows, with support for caching, rate limiting, and enterprise Slack workspaces.

## Build, Test, and Lint Commands

All commands are in the `Makefile` (use `make help` for full list):

### Building
```bash
make build              # Build both slack-mcp-server and slack-cli
make build-cli         # Build only the CLI tool
make build-all-platforms  # Build for all OS/arch combinations (darwin, linux, windows; amd64, arm64)
make build-dxt         # Build DTX extension bundle
```

### Testing
Tests use naming convention: `TestUnit*` (unit) and `TestIntegration*` (integration).

```bash
make test              # Run only unit tests (matches ".*Unit.*")
make test-integration  # Run only integration tests (matches ".*Integration.*")

# Run a specific test
go test -count=1 -v -run="TestUnitParseFlexibleDate" ./pkg/handler

# Run all tests (both unit and integration)
go test -count=1 -v ./...
```

Integration tests require:
- `SLACK_MCP_OPENAI_API`: OpenAI API key (for LLM-powered tests)
- `SLACK_MCP_XOXP_TOKEN`: Slack user token (for Slack API access)

### Code Quality
```bash
make format            # Run `go fmt ./...`
make tidy              # Run `go mod tidy`
make deps              # Download dependencies with `go mod download`
```

Run `make build` before committing — it calls `tidy` and `format` automatically.

## Architecture

### Package Structure

| Package | Purpose |
|---------|---------|
| `cmd/slack-mcp-server` | MCP server entry point; handles transport setup (stdio/SSE/HTTP) and CLI flags |
| `cmd/slack-cli` | Standalone CLI tool; uses `directCaller` to invoke handlers without MCP |
| `pkg/handler` | MCP tool implementations: `ConversationsHandler`, `ChannelsHandler`, `UsergroupsHandler` |
| `pkg/provider` | Slack API layer with caching and fallback logic; splits `edge` (browser-based) and `api` (standard SDK) |
| `pkg/server` | MCP server and authentication logic; houses `auth` subpackage |
| `pkg/transport` | HTTP transport with proxy support, TLS, and custom user agents |
| `pkg/limiter` | Rate limiting and retry logic for Slack API calls |
| `pkg/text` | Text formatting and parsing utilities |
| `pkg/version` | Version info injected at build time via ldflags |
| `pkg/test/util` | Test helpers: MCP setup, ngrok forwarding, mocking |

### Data Flow: Message Handling

1. **Handler** (e.g., `conversations.go`) receives MCP request → calls **Provider** API methods
2. **Provider** checks **Cache** first, then calls Slack API (via SDK or edge/browser fallback)
3. **Limiter** wraps API calls with retry and backoff logic
4. Results marshaled to **CSV** format (see `Message` struct, gocsv tags)
5. CSV returned as base64-encoded string to MCP client

### Key Interfaces

- `caller` (cmd/slack-cli/main.go): Allows slack-cli to invoke tools directly without MCP
- `Provider` pattern: Multiple implementations (caching, fallback, etc.)
- CSV serialization: Handlers use `gocsv` tags on structs to define output columns

## Key Conventions

### Test Naming
- `TestUnit*`: Unit tests (no external API calls). Run with `make test`.
- `TestIntegration*`: Integration tests (call real Slack API + OpenAI). Require env vars. Run with `make test-integration`.

Example:
```go
func TestUnitParseFlexibleDate(t *testing.T) { ... }
func TestIntegrationConversations(t *testing.T) { ... }
```

### Error Handling
- Slack API errors wrapped in custom types (see `slack_error_test.go`)
- Use `require` (testify) for test assertions; use `assert` for soft checks

### Message Structure
The `Message` struct (handler/conversations.go) defines CSV columns via gocsv tags:
```go
type Message struct {
    MsgID         string `json:"msgID"`          // maps to CSV header "msgID"
    Text          string `json:"text"`           // maps to CSV header "text"
    // ...
}
```
Output is always base64-encoded CSV. Use this format when adding new tools.

### Environment Variables
- `SLACK_MCP_XOXP_TOKEN`: User token (stealth mode)
- `SLACK_MCP_XOXB_TOKEN`: Bot token
- `SLACK_MCP_OAUTH_TOKEN`: OAuth token
- `SLACK_MCP_ADD_MESSAGE_TOOL`: Comma-separated channel IDs to enable message posting (default: disabled)
- `SLACK_MCP_ENABLED_TOOLS`: Comma-separated list of enabled tools (default: all)
- `SLACK_MCP_OPENAI_API`: OpenAI API key (integration tests only)
- `SLACK_MCP_CACHE_*`: Various cache settings
- `SLACK_MCP_PROXY_*`: Proxy configuration
- For more, see docs/03-configuration-and-usage.md

### Provider Layer Pattern
The `provider` package supports fallback logic:
- Primary: Standard Slack SDK calls
- Fallback (edge): Browser-based extraction (no API call needed)

This enables stealth mode — if a token can't call the API, the edge provider tries browser extraction.

### Build-Time Flags
Makefile injects version info at build time:
```
-X 'github.com/korotovsky/slack-mcp-server/pkg/version.CommitHash=<git hash>'
-X 'github.com/korotovsky/slack-mcp-server/pkg/version.Version=<git tag>'
-X 'github.com/korotovsky/slack-mcp-server/pkg/version.BuildTime=<timestamp>'
```
Use these for debugging when version info is needed.

## Common Workflows

### Adding a New MCP Tool
1. Create handler method in `pkg/handler/{domain}.go` (e.g., `conversations.go`)
2. Define input/output structs with JSON/gocsv tags
3. Add unit test with `TestUnit*` naming
4. Add tool definition in `pkg/server/server.go` if needed
5. Update docs in README.md and docs/
6. Run `make test` to verify

### Debugging Transport Issues
- Stdio (default): Check logs; stderr contains debug output if `-t stdio` is used
- SSE: Check HTTP headers and streaming response format
- HTTP: Use curl to test endpoints directly

Use `-t` or `-transport` flag: `./build/slack-mcp-server -t sse`

### Updating Dependencies
```bash
go get -u <module>    # Update a specific module
go mod tidy           # Clean up unused deps
make build            # Verify build and format
```

## Release Process

Tag releases with semantic versioning:
```bash
make release TAG=v1.2.3
```

This:
1. Creates git tag `v1.2.3`
2. Pushes tag to origin
3. Makefile then builds DXT extension and publishes npm packages via `make npm-publish`

## Testing Integration Tests Locally

Integration tests require:
1. A valid Slack workspace token (SLACK_MCP_XOXP_TOKEN)
2. OpenAI API key (SLACK_MCP_OPENAI_API)
3. ngrok (auto-downloaded by test setup)

Set env vars and run:
```bash
SLACK_MCP_XOXP_TOKEN=xoxp-... SLACK_MCP_OPENAI_API=sk-... make test-integration
```

Tests use ngrok to create a public URL for the MCP server and validate end-to-end flows with LLM prompts.
