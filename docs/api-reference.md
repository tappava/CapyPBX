# API reference

Generated from the OpenAPI description with `go run ./tools/apidoc > docs/api-reference.md`.
Request and response fields, examples and a "try it" button are in the interactive docs at
`http://<pbx>:8080/api/docs`. The raw description: `capypbx openapi` or `/api/openapi.json`.

Contents: [AI agents](#ai-agents) · [API keys](#api-keys) · [Authentication](#authentication) · [Backups](#backups) · [Block list](#block-list) · [Call parking](#call-parking) · [Call recording](#call-recording) · [Calls](#calls) · [Conference rooms](#conference-rooms) · [Devices](#devices) · [Extensions](#extensions) · [Feature codes](#feature-codes) · [Groups and chains](#groups-and-chains) · [IVR menus](#ivr-menus) · [Logging](#logging) · [Phonebook](#phonebook) · [Prompts and music](#prompts-and-music) · [Provisioning](#provisioning) · [Queues](#queues) · [Routing](#routing) · [Security](#security) · [Settings](#settings) · [System](#system) · [Time control](#time-control) · [Trunks](#trunks) · [Users](#users) · [Voicemail](#voicemail)

## AI agents

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/agents` | AI agents |
| POST | `/api/v1/agents` | Allow an AI agent (returns its key once) |
| GET | `/api/v1/agents/bundle` | Extension for Claude Desktop (.mcpb) for the operating system the PBX runs on |
| GET | `/api/v1/agents/changes` | What AI agents changed or want to change, newest first |
| POST | `/api/v1/agents/changes/{id}/approve` | Approve a change that an AI agent prepared (signed-in users only, not with an API key) |
| POST | `/api/v1/agents/changes/{id}/reject` | Reject a change that an AI agent prepared |
| POST | `/api/v1/agents/changes/{id}/undo` | Undo a change by an AI agent |
| GET | `/api/v1/agents/settings` | Settings of the access for AI agents (MCP, local network only) |
| PUT | `/api/v1/agents/settings` | Switch the access for AI agents on or off |
| PUT | `/api/v1/agents/{id}` | Change the name and permissions of an AI agent |
| DELETE | `/api/v1/agents/{id}` | Revoke the key of an AI agent and reject its open requests |

## API keys

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/api-keys` | List API keys |
| POST | `/api/v1/api-keys` | Create API key |
| DELETE | `/api/v1/api-keys/{id}` | Revoke API key |

## Authentication

| Method | Path | What it does |
|---|---|---|
| POST | `/api/v1/auth/login` | Log in (sets the session cookie) |
| POST | `/api/v1/auth/logout` | Log out |
| GET | `/api/v1/auth/me` | Who am I? |
| PUT | `/api/v1/auth/me/language` | Change own language |
| PUT | `/api/v1/auth/me/password` | Change own password |

## Backups

| Method | Path | What it does |
|---|---|---|
| POST | `/api/v1/backups/restore` | Preview or restore an uploaded backup file |
| POST | `/api/v1/backups/run` | Make a backup now |
| GET | `/api/v1/backups/runs` | Recent backup runs |
| GET | `/api/v1/backups/settings` | Backup schedule, retention and encryption |
| PUT | `/api/v1/backups/settings` | Change the backup schedule, retention and encryption |
| GET | `/api/v1/backups/targets` | Backup targets (without any, the built-in folder data/backups is used) |
| POST | `/api/v1/backups/targets` | Add a backup target |
| PUT | `/api/v1/backups/targets/{id}` | Change a backup target (secrets sent as ******** stay unchanged) |
| DELETE | `/api/v1/backups/targets/{id}` | Remove a backup target (its files stay) |
| GET | `/api/v1/backups/targets/{id}/files` | Backups at a target, newest first |
| GET | `/api/v1/backups/targets/{id}/files/{name}` | Download a backup file |
| POST | `/api/v1/backups/targets/{id}/files/{name}/restore` | Preview or restore a backup stored at a target |
| POST | `/api/v1/backups/targets/{id}/test` | Check that a target can be reached |

## Block list

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/blocklist` | Blocked callers |
| POST | `/api/v1/blocklist` | Block a caller |
| GET | `/api/v1/blocklist/anonymous` | What happens to callers without a number |
| PUT | `/api/v1/blocklist/anonymous` | Set what happens to callers without a number |
| PUT | `/api/v1/blocklist/{id}` | Change a block list entry |
| DELETE | `/api/v1/blocklist/{id}` | Remove a block list entry |

## Call parking

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/park` | Parked calls |
| GET | `/api/v1/park/settings` | Call parking settings |
| PUT | `/api/v1/park/settings` | Change call parking settings |

## Call recording

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/call-records/{id}/recording` | Listen to a call recording (stereo WAV: caller left, called party right) |
| DELETE | `/api/v1/call-records/{id}/recording` | Delete a call recording |
| GET | `/api/v1/recording/settings` | Call recording settings |
| PUT | `/api/v1/recording/settings` | Change call recording settings |

## Calls

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/call-records` | Call log |
| GET | `/api/v1/calls` | Active calls |
| DELETE | `/api/v1/calls/{id}` | End call |

## Conference rooms

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/conferences` | Conference rooms with their participants |
| POST | `/api/v1/conferences` | Create a conference room |
| GET | `/api/v1/conferences/{id}` | Conference room |
| PUT | `/api/v1/conferences/{id}` | Change a conference room |
| DELETE | `/api/v1/conferences/{id}` | Delete a conference room |
| PUT | `/api/v1/conferences/{id}/members/{member}` | Mute or unmute a participant |
| DELETE | `/api/v1/conferences/{id}/members/{member}` | Remove a participant (their call ends) |

## Devices

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/devices` | Phones |
| POST | `/api/v1/devices` | Register a phone by MAC address in advance |
| PUT | `/api/v1/devices/{id}` | Change a phone (assign an extension) |
| DELETE | `/api/v1/devices/{id}` | Remove a phone |
| GET | `/api/v1/devices/{id}/config` | Preview the configuration file of a phone |
| POST | `/api/v1/devices/{id}/config/preview` | Preview the configuration file of a phone with unsaved extra lines |
| GET | `/api/v1/devices/{id}/extra` | Extra configuration lines of a single phone |
| PUT | `/api/v1/devices/{id}/extra` | Set extra configuration lines for a single phone |
| POST | `/api/v1/devices/{id}/reboot` | Restart the phone |
| POST | `/api/v1/devices/{id}/resync` | Reload the configuration on the phone |
| GET | `/api/v1/registrations` | Active SIP registrations |

## Extensions

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/extensions` | Extensions with live status |
| POST | `/api/v1/extensions` | Create extension |
| GET | `/api/v1/extensions/{id}` | Get an extension |
| PATCH | `/api/v1/extensions/{id}` | Update extension (only fields sent) |
| DELETE | `/api/v1/extensions/{id}` | Delete extension |
| GET | `/api/v1/extensions/{id}/permissions` | Dialing permissions of an extension |
| PUT | `/api/v1/extensions/{id}/permissions` | Set dialing permissions |
| GET | `/api/v1/extensions/{id}/sip-credentials` | SIP credentials for setting up the phone |
| POST | `/api/v1/extensions/{id}/sip-password` | Generate new SIP password |

## Feature codes

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/feature-codes` | Feature codes dialed on the phones |
| PUT | `/api/v1/feature-codes` | Change feature codes (only the features sent) |
| POST | `/api/v1/feature-codes/reset` | Restore the factory feature codes |

## Groups and chains

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/groups` | Groups with members |
| POST | `/api/v1/groups` | Create group |
| GET | `/api/v1/groups/{id}` | Get a group |
| PUT | `/api/v1/groups/{id}` | Update group |
| DELETE | `/api/v1/groups/{id}` | Delete group |
| GET | `/api/v1/ringchains` | Ring chains |
| POST | `/api/v1/ringchains` | Create ring chain |
| GET | `/api/v1/ringchains/{id}` | Get a ring chain |
| PUT | `/api/v1/ringchains/{id}` | Update ring chain |
| DELETE | `/api/v1/ringchains/{id}` | Delete ring chain |

## IVR menus

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/ivrs` | IVR menus with key mapping |
| POST | `/api/v1/ivrs` | Create IVR menu |
| GET | `/api/v1/ivrs/{id}` | Get an IVR menu |
| PUT | `/api/v1/ivrs/{id}` | Update IVR menu |
| DELETE | `/api/v1/ivrs/{id}` | Delete IVR menu |
| POST | `/api/v1/ivrs/{id}/simulate` | Test call simulator: run through the menu with inputs |

## Logging

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/logs` | Recent log entries (live view) |
| GET | `/api/v1/logs/areas` | Log areas |
| GET | `/api/v1/logs/files` | Log files on disk (current and rotated) |
| GET | `/api/v1/logs/files/{name}` | Download a log file |
| GET | `/api/v1/logs/levels` | Log level per area |
| PUT | `/api/v1/logs/levels` | Change log level per area |

## Phonebook

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/contacts` | Phonebook |
| POST | `/api/v1/contacts` | Create a phonebook entry |
| GET | `/api/v1/contacts/categories` | Categories in use |
| GET | `/api/v1/contacts/export` | Export the phonebook |
| POST | `/api/v1/contacts/import` | Import contacts from CSV or vCard |
| GET | `/api/v1/contacts/{id}` | Phonebook entry |
| PUT | `/api/v1/contacts/{id}` | Change a phonebook entry |
| DELETE | `/api/v1/contacts/{id}` | Delete a phonebook entry |

## Prompts and music

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/media/info` | System prompts, feature codes, text-to-speech |
| PUT | `/api/v1/media/settings` | Choose music on hold |
| GET | `/api/v1/media/system-prompts/{lang}/{key}` | Listen to a built-in prompt (WAV) |
| GET | `/api/v1/playlists` | Playlists |
| POST | `/api/v1/playlists` | Create playlist |
| PUT | `/api/v1/playlists/{id}` | Update playlist |
| DELETE | `/api/v1/playlists/{id}` | Delete playlist |
| POST | `/api/v1/playlists/{id}/items` | Upload track (WAV or MP3) |
| GET | `/api/v1/playlists/{id}/items/{item}` | Listen to track (WAV) |
| GET | `/api/v1/prompts` | Prompts with files per language |
| POST | `/api/v1/prompts` | Create prompt |
| GET | `/api/v1/prompts/{id}` | Get a prompt |
| PUT | `/api/v1/prompts/{id}` | Rename prompt |
| DELETE | `/api/v1/prompts/{id}` | Delete prompt |
| GET | `/api/v1/prompts/{id}/files/{lang}` | Listen to prompt (WAV) |
| PUT | `/api/v1/prompts/{id}/files/{lang}` | Upload prompt (WAV or MP3) |
| DELETE | `/api/v1/prompts/{id}/files/{lang}` | Remove a prompt's language file |
| POST | `/api/v1/prompts/{id}/files/{lang}/tts` | Generate prompt from text |

## Provisioning

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/extensions/{id}/blf-keys` | Line keys of an extension's phone |
| PUT | `/api/v1/extensions/{id}/blf-keys` | Set the line keys of an extension's phone |
| POST | `/api/v1/extensions/{id}/blf-keys/from-groups` | Suggest line keys from the members of the extension's groups (not saved) |
| GET | `/api/v1/extensions/{id}/inherited-keys` | Keys an extension inherits from its template (its own keys override them) |
| GET | `/api/v1/provisioning/models` | Phone models with firmware and extra configuration |
| PUT | `/api/v1/provisioning/models/{model}/config` | Set extra configuration lines for a model (* = all) |
| PUT | `/api/v1/provisioning/models/{model}/firmware` | Upload the firmware file for a model |
| DELETE | `/api/v1/provisioning/models/{model}/firmware` | Remove the firmware of a model |
| GET | `/api/v1/provisioning/settings` | Provisioning settings and URL |
| PUT | `/api/v1/provisioning/settings` | Change the provisioning settings |
| GET | `/api/v1/provisioning/templates` | Named configuration templates |
| POST | `/api/v1/provisioning/templates` | Create a named configuration template |
| PUT | `/api/v1/provisioning/templates/{id}` | Change a named configuration template |
| DELETE | `/api/v1/provisioning/templates/{id}` | Delete a named configuration template (its phones keep working without it) |
| POST | `/api/v1/provisioning/templates/{id}/copy` | Copy a named configuration template |
| POST | `/api/v1/provisioning/token` | Generate a new provisioning URL (phones must be pointed at it again) |

## Queues

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/queues` | Queues with agents |
| POST | `/api/v1/queues` | Create queue |
| GET | `/api/v1/queues/{id}` | Get a queue |
| PUT | `/api/v1/queues/{id}` | Update queue |
| DELETE | `/api/v1/queues/{id}` | Delete queue |
| PUT | `/api/v1/queues/{id}/agents/{number}` | Log agent in/out or pause |
| GET | `/api/v1/queues/{id}/live` | Waiting callers and agent status right now |
| GET | `/api/v1/queues/{id}/stats` | Statistics and service level |

## Routing

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/routes/inbound` | Inbound routes |
| POST | `/api/v1/routes/inbound` | Create inbound route |
| PUT | `/api/v1/routes/inbound/{id}` | Update inbound route |
| DELETE | `/api/v1/routes/inbound/{id}` | Delete inbound route |
| GET | `/api/v1/routes/outbound` | Outbound routes |
| POST | `/api/v1/routes/outbound` | Create outbound route |
| PUT | `/api/v1/routes/outbound/{id}` | Update outbound route |
| DELETE | `/api/v1/routes/outbound/{id}` | Delete outbound route |
| GET | `/api/v1/schedules` | Schedules |
| POST | `/api/v1/schedules` | Create schedule |
| PUT | `/api/v1/schedules/{id}` | Update schedule |
| DELETE | `/api/v1/schedules/{id}` | Delete schedule |

## Security

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/security/allowlist` | Allowlist (never banned) |
| POST | `/api/v1/security/allowlist` | Add network to the allowlist |
| DELETE | `/api/v1/security/allowlist/{id}` | Remove network from the allowlist |
| GET | `/api/v1/security/bans` | Banned IP addresses |
| POST | `/api/v1/security/bans` | Ban an IP permanently by hand |
| POST | `/api/v1/security/bans/{id}/permanent` | Make ban permanent |
| DELETE | `/api/v1/security/bans/{ip}` | Lift the ban on an IP |
| GET | `/api/v1/security/rules` | Fail2ban rules per area |
| PUT | `/api/v1/security/rules/{scope}` | Change fail2ban rule |

## Settings

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/settings/certificate` | SIP TLS certificate |
| PUT | `/api/v1/settings/certificate` | Install a certificate for SIP over TLS (takes effect after a restart) |
| DELETE | `/api/v1/settings/certificate` | Go back to the generated self-signed certificate |
| GET | `/api/v1/settings/system` | Network, ports, language and log retention |
| PUT | `/api/v1/settings/system` | Change the startup settings (most take effect after a restart) |
| PUT | `/api/v1/settings/update` | Turn the daily update check on or off |
| POST | `/api/v1/system/restart` | Restart the PBX (running calls are dropped) |

## System

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/audit` | Audit log: who changed what and when |
| GET | `/api/v1/dashboard` | Overview: numbers of today, active calls, trunks, recent changes |
| GET | `/api/v1/health` | Health check |
| GET | `/api/v1/i18n/{lang}` | All texts of a language |
| GET | `/api/v1/settings/mail` | Mail server for emails (e.g. voicemail) |
| PUT | `/api/v1/settings/mail` | Configure mail server |
| POST | `/api/v1/settings/mail/test` | Send test email |
| GET | `/api/v1/system/info` | Name, version and languages of the PBX |
| GET | `/api/v1/system/update` | Whether a newer version is available |
| POST | `/api/v1/system/update/check` | Check for a newer version now |

## Time control

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/holidays` | Public holidays of a region in a year |
| GET | `/api/v1/holidays/regions` | Regions with built-in public holiday lists |
| GET | `/api/v1/time-rules` | Time rules of inbound routes, groups and chains |
| POST | `/api/v1/time-rules` | Create time rule |
| PUT | `/api/v1/time-rules/{id}` | Update time rule |
| DELETE | `/api/v1/time-rules/{id}` | Delete time rule |

## Trunks

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/trunks` | All trunks with status |
| POST | `/api/v1/trunks` | Create trunk |
| GET | `/api/v1/trunks/{id}` | Get a trunk |
| PATCH | `/api/v1/trunks/{id}` | Update trunk (only fields set) |
| DELETE | `/api/v1/trunks/{id}` | Delete trunk (its routes are deleted too) |
| POST | `/api/v1/trunks/{id}/test` | Test the connection to the provider |

## Users

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/users` | Logins of the web UI |
| POST | `/api/v1/users` | Create a login |
| PUT | `/api/v1/users/{id}` | Change a login |
| DELETE | `/api/v1/users/{id}` | Delete a login |

## Voicemail

| Method | Path | What it does |
|---|---|---|
| GET | `/api/v1/mailboxes` | Voicemail boxes with number of new messages |
| POST | `/api/v1/mailboxes` | Create voicemail box |
| PUT | `/api/v1/mailboxes/{id}` | Update voicemail box |
| DELETE | `/api/v1/mailboxes/{id}` | Delete voicemail box with all messages |
| GET | `/api/v1/voicemails` | Messages (new first) |
| PATCH | `/api/v1/voicemails/{id}` | Mark message as read/unread |
| DELETE | `/api/v1/voicemails/{id}` | Delete message |
| GET | `/api/v1/voicemails/{id}/audio` | Listen to message (WAV) |
