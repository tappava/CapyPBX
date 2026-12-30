# AI agents (MCP)

The PBX has a built-in [MCP](https://modelcontextprotocol.io) server, so AI programs such as
Claude Code, Claude Desktop, Codex or VS Code can read it and, if allowed, operate it.

- **Off by default.** Switch it on under **Settings → AI agents**.
- **Local network only.** `/mcp` answers requests from loopback and private addresses. Public
  addresses, public host names, and requests with proxy or tunnel headers are refused. There is no
  switch for this.
- **Own keys.** Agent keys (`tfm_...`) work for MCP only; the REST API rejects them, and MCP
  rejects API keys.

## Connect

Create an agent in the web UI. It shows the key once, together with these snippets:

```
claude mcp add --transport http capypbx http://192.168.1.5:8080/mcp --header "Authorization: Bearer tfm_..."
```

```toml
# ~/.codex/config.toml
[mcp_servers.capypbx]
url = "http://192.168.1.5:8080/mcp"
http_headers = { "Authorization" = "Bearer tfm_..." }
```

Programs that can only start a local command use the bridge. It talks MCP on standard input and
output and passes everything on to the PBX:

```
TFA_MCP_URL=http://192.168.1.5:8080/mcp TFA_MCP_KEY=tfm_... capypbx mcp
```

`capypbx mcp-bundle [-o FILE] [-url URL]` packs the program into an extension for Claude
Desktop (`.mcpb`) for the operating system it runs on. The web UI offers the same file for download.

The LAN connection is plain HTTP, like the web UI: anyone who can record the traffic in your network
can read the key.

## Levels

| Level | Tools |
|---|---|
| read (always) | `list_calls`, `active_calls`, `list_extensions`, `get_extension`, `list_phones`, `daily_stats`, `list_queues`, `queue_stats`, `search_phonebook`, `list_blocked_numbers`, `list_conference_rooms`, `list_phone_templates`, `list_changes` |
| harmless changes | `set_do_not_disturb`, `set_hide_number`, `set_forwarding`, `block_number`, `unblock_number`, `create_conference_room`, `undo_change` |
| with approval | `propose_create_extension`, `propose_rename_extension`, `propose_delete_extension`, `propose_assign_template`, `propose_set_keys`, `propose_delete_conference_room`, and `set_forwarding` to outside numbers that are not in the phonebook |

Requests for approval wait 15 minutes for a click by a signed-in admin; an API key cannot approve.
Every change is logged with the agent, the old and the new value. The number of changes per agent and
hour is limited (20 unless changed).

## How it is built

`internal/mcp` offers tools, not the REST API. The tools call the REST API inside the process, so
validation, audit log and events are the same as for everyone else. `routes.go` lists every operation
and field they can reach at each level; `TestTaboo` fails when trunks, routes, passwords, users, keys,
settings, backups, recordings or logs show up there. Answers are built from selected fields, texts are
shortened and stripped of control characters, and names are marked as untrusted, because callers
choose their own display names.
