# harbiz-mcp

Ask a local Model Context Protocol (MCP) client about your Harbiz schedule and the exercises your trainer prescribed. Keep a local copy of past routines. This unofficial client reads training data. It cannot mark workouts complete, submit results or send chat messages.

## Install

Build from a checkout with Go 1.27 or newer. The binary includes SQLite through the pure Go driver `modernc.org/sqlite`.

```sh
go install ./cmd/harbiz-mcp
```

By default Go installs the binary in the bin directory under GOPATH. After publication, the module install path will be `github.com/ppicom/harbiz-mcp/cmd/harbiz-mcp@latest`. Release archives include one executable for macOS, Linux or Windows on AMD64 or ARM64. Compare the archive's SHA-256 digest with SHA256SUMS before extracting it.

## Connect

Run the binary without arguments. Use `harbiz-mcp --help` to print the command syntax. Your client communicates through standard input and output. There is no network listener or interactive prompt.

Example Claude Desktop configuration for an existing token file. Replace both paths with absolute paths and merge the entry into your existing MCP servers.

```json
{
  "mcpServers": {
    "harbiz": {
      "command": "/absolute/path/to/harbiz-mcp",
      "env": {
        "HARBIZ_TOKEN_FILE": "/absolute/path/to/session.json"
      }
    }
  }
}
```

Restart Claude Desktop. Try “What does my trainer have planned this week?” Then ask “Explain the first workout in order. Include the trainer's notes and link each available video.” Compare the response against Harbiz. The model receives the prescriptions it requests. Check your client's privacy settings before connecting. The [ChatGPT connection guide](https://developers.openai.com/plugins/deploy/connect-chatgpt) describes a public endpoint or a tunnel. This release supports local stdio only.

Choose one credential source per installation.

- Supply a private JSON file with an `authorization` field containing the word Bearer, a space and a client-scoped token. Restrict it to your OS account. Set `HARBIZ_TOKEN_FILE` or use the default session.json in the app config directory.
- Alternatively inject both `HARBIZ_EMAIL` and `HARBIZ_PASSWORD` through the process environment. They take priority. A partial pair fails. Set `HARBIZ_CLIENT_ID` if you have multiple trainer accounts. The first request logs in, lists accounts and exchanges the user token for a client token. These are the only authentication operations. This route has been tested with replayed responses only.

After a successful training read and account check, login saves the client token to the default session.json. It replaces a prior default session. Remove both login variables to reuse that file on restart, including when offline. An expired token requires replacement or a fresh login. Never put credentials in prompts, command arguments, a public checkout or a bug report.

## Read and preserve sessions

| Tool | Arguments | Behaviour |
| --- | --- | --- |
| `get_schedule` | Optional `from` and `to` | Defaults to Monday through Sunday in the host's local time zone. Returns sorted workouts with completion status. |
| `get_session` | `id` from the schedule's `_id` | Returns ordered blocks, exercises, targets, rest in seconds, rounds, notes and supplied media links. |
| `sync_sessions` | Optional `from` and `to` | Imports every workout in a range, even if you never opened it. Writes only to local storage. |

Use inclusive calendar dates. Supply both bounds or neither. Set `HARBIZ_SYNC_FROM` and `HARBIZ_SYNC_TO` to define the default import period for both clients. Without configured bounds, supply both dates explicitly. Choose a start date before your earliest expected workout. Harbiz's retention and maximum query span are unknown. The report sets `historyBoundsKnown` to false. A complete report only covers the requested interval and the workouts returned by Harbiz.

```sh
harbiz-mcp sync --from 2024-01-01 --to 2026-12-31
harbiz-mcp version
```

Sync processes 28 days at a time. Both boundaries included workouts in read-only checks. Empty periods do not end a scan. Repeat the command to refresh edits or retry the reported gaps. A partial sync returns a nonzero exit code. The report lists any failed windows under `gaps`. A cached response never counts as a successful sync. Long imports may exceed a client's timeout. Use the command line for a large initial import.

Reads try Harbiz first. Schedule reads save summaries. Session reads and sync save full prescriptions. A successful empty schedule does not erase older rows. Past missing sessions appear separately under `archived`. On network failures the server can return dated local copies for a previously verified token. The `cachedRanges` timestamps describe schedule coverage. Check `gaps` for missing dates. A rejected token loses offline access. Keep the rejection files with the other account bindings when backing up the configuration. Restart the server to change accounts. Each process stays bound to its first verified account.

Find session.json and the archive folder under `harbiz-mcp` in the OS user config directory. On macOS this is under ~/Library/Application Support, on Linux under XDG_CONFIG_HOME or ~/.config, and on Windows under AppData/Roaming. These files are private but unencrypted. Back up the archive and protect its token binding files. Videos are links only. Harbiz may refresh temporary image links without changing the prescription. Sync saves the new links and counts the plan as unchanged. Cached links can expire. A cached briefing keeps the original title and date with the prescription. Check `summary.event` and `summary.seen` for later schedule changes. The `fetched` and `seen` timestamps use the start of each request so a delayed response cannot replace newer data. Completion changes update status without counting as prescription edits. Sync saves full details before marking a date range as covered. The archive keeps one prescription per session and excludes submitted weights, reps, ratings and comments.

### Restoring a backup

The app restricts its own directories and files to your operating system account. You manage the permissions of any separate file you supply through `HARBIZ_TOKEN_FILE`.

Each database records its owner. The server refuses to read or update a database that belongs to a different account. It also refuses populated databases from early builds that lack an owner record. Keep the original backup. To start fresh, stop all server and sync processes, move the archive folder to a private backup location and sync again. Harbiz may no longer have some historical sessions.

## Development

- Run `make test` with dependencies already cached for offline tests. Run `go test -race ./...` and `go vet ./...` before releasing.
- To check a live week, set `HARBIZ_TOKEN_FILE` to an existing private file. Run `make record` with optional `RECORD_FROM=YYYY-MM-DD`. This uses GET requests only. It saves private response bodies under .secrets and creates synthetic candidates beside them. Keep all raw recordings private.
- Inspect candidates for sensitive content and adapt the synthetic schedule and matching details in internal/harbiz/testdata. Keep test IDs and replay routes consistent. Review changes in the failing tests. Run `make snapshots` to rebuild expected MCP output from those fixtures, then review the diff. Recording never updates expectations.
- Run `make release` to build six archives. A version tag triggers a draft GitHub release. The release includes a generated Homebrew formula. After publishing the release, copy the formula into Formula/harbiz-mcp.rb in the Homebrew tap and test it before announcing the tap.

MIT licensed. Harbiz does not publish this API. Report changes with synthetic examples only.
