# Changelog

All notable changes to CapyPBX. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow
[Semantic Versioning](https://semver.org/): a release tag `v1.2.3` builds version `1.2.3`.
The API under `/api/v1` stays compatible within a major version.

## [1.0.0] - 2026-12-30

First release.

### AI agents (MCP)
- AI programs such as Claude Code, Claude Desktop, Codex or VS Code can use the PBX through MCP at `/mcp`, in the local network only and off by default; requests from public addresses or through proxies and tunnels are always refused
- New **Settings → AI agents** tab: a key per agent, three levels (read, harmless changes, changes with approval), requests to approve, change log with undo, a limit per hour, optional masking of outside numbers
- `capypbx mcp` connects programs that can only start local commands; `capypbx mcp-bundle` writes the extension for Claude Desktop
- API: `/agents`, `/agents/settings`, `/agents/changes`, `/agents/bundle`; event `agent.changed`

### Licences and privacy
- `THIRD-PARTY-LICENSES.txt` with the licence texts of all included libraries, part of every package; `tools/licenses` generates it
- The API docs at `/api/docs` are built in and no longer load a script from the internet
- G.722 is an own implementation after the ITU-T Recommendation; overdriven audio is limited instead of crackling
- `THIRD-PARTY-LICENSES.txt` also names the origin of the AI-generated prompt voices

### Security
- Conference PINs are only shown to callers with the `admin` permission; others see `has_pin` and `has_host_pin`

### Fixed
- The dashboard no longer covers another page that was opened right after a change

### Feature codes on the phone
- Every feature code is configurable: new **Settings → Codes** tab to change or switch off each code; codes must not overlap, and provisioned phones get matching keys after a change
- New codes: forwarding always/no answer/busy (`*21`/`*61`/`*67` + target, the code alone turns it off), do not disturb (`*76`), withhold the number for one call (`*31` + number) or permanently (`*32`), block the last outside caller (`*30`); each change is confirmed by a prompt and shows up live in the web UI
- Extensions gained "Withhold the number on outside calls" (`hide_number`); outside calls then go out anonymously with `Privacy: id`
- API: `GET/PUT /feature-codes`, `POST /feature-codes/reset`

### Block list
- Block outside callers by number or prefix (`+49900*`): reject, play a message or send them to a target, optionally until a date; hit counter, import of many numbers, a ⊘ button in the extension's call list
- Callers without a number: put through, reject, message or a target, optionally only while a schedule is closed
- VIP contacts from the phonebook always get through; blocked calls appear in the call log as `blocked`
- API: `/blocklist` (list, create, update, delete), `GET/PUT /blocklist/anonymous`

### Call parking
- Transfer a call to `70` and it waits with music on the first free slot (`71` to `79`); any phone takes it by dialing the slot; after a timeout it rings back at the person who parked it, then goes to a fallback target
- New "park" key type for phones: lit while a call waits on the slot
- Parking card on the Groups page with live slots and settings
- API: `GET /park`, `GET/PUT /park/settings`

### Call recording
- Calls are recorded as stereo WAV (caller left, called party right) in `data/recordings`: automatically (off, calls with outside parties, all calls), per extension "always" or "never" (never wins), or on demand with `*1` during the call (start, pause, resume)
- Optional announcement "This call is being recorded" to both parties, automatic deletion after a retention period (default 30 days)
- New **Settings → Recording** tab with the list of recorded calls, player, download and delete (administrators only, every play is audited); active calls show **● REC** on the dashboard
- API: `GET/PUT /recording/settings`, `GET/DELETE /call-records/{id}/recording`, `GET /call-records?recorded=true`, extensions gained `record`, call records gained `recorded`, active calls gained `recording`

### Calls page
- New "Calls" page: all calls of the PBX in one place, live, with filters (active, missed, answered, inbound, outbound, internal, recorded), period and search; active calls can be hung up there
- The dashboard tiles "Calls now", "Calls today" and "Missed today" open the matching list, and the dashboard shows the latest calls; "Missed today" no longer counts callers turned away by the block list
- API: `GET /call-records` gained `search`, `direction`, `answered`, `missed` and `days`

### Conference rooms
- New "Conferences" page: rooms with their own number, participant PIN and host PIN, maximum participants, "wait for the host" and "end with the host"
- A mixer in pure Go (16 kHz HD) lets everyone hear everyone else; join and leave tones, the number of participants on joining, `*6` mutes, `#` tells the number of participants
- Live list of participants with mute and remove; BLF keys on a room number are lit while it is in use
- API: `/conferences` (list, create, update, delete), `PUT/DELETE /conferences/{id}/members/{member}`

### Phone keys in templates
- Templates now hold a key layout: a visual editor draws the phone's keys like on the device (pages of ten, sized for a chosen model), a click sets type, target and label, dragging swaps two keys, and the live preview jumps to the selected key
- More key types: voicemail, do not disturb, group pickup, transfer, hold, conference, call forwarding, phonebook, call history and "empty" (hides a template key)
- Templates can be assigned to extensions: they follow the person to every phone, including a new one; the extension's own keys override the template key by key
- The line keys dialog of an extension uses the same editor and shows the template's keys dashed
- API: templates gained `model` and `keys`, extensions gained `template_id`, new `GET /extensions/{id}/inherited-keys`, the config preview takes unsaved `keys` and `template_id`

### Help
- New "Help" page in the sidebar: a complete manual in German and English (27 chapters, from first steps to troubleshooting and a glossary) with screenshots that open large
- Full-text search across the manual with highlighted results; umlauts can be typed as ae/oe/ue
- Every page has a "Help" button (and the `?` key) that opens the chapter for that page
- `tools/helpshots` regenerates all screenshots with demo data and simulated phones

### Navigation
- The top menu is now a sidebar with icons and sections (Overview, Telephony, System); it collapses to icons only and remembers that, and becomes a drawer on phones and narrow windows

### System prompts
- New, natural sounding voices for all built-in prompts, a friendly young woman in German (generated with Qwen3-TTS, designed from a description, not a real person) and the Piper voice Cori in English; see `tools/promptgen`

### Time control
- New "Time control" page: rules redirect calls of an inbound route, group or chain to another target (extension, group, chain, queue, IVR, voicemail or external number) while a schedule is closed, or while it is open; the first matching rule wins
- Schedules: public holidays by region (all 16 German states, Austria, Switzerland) and closed-day ranges such as `12-24..01-01` or `2026-08-03..2026-08-21`
- API: `GET /holidays/regions`, `GET /holidays`, `/time-rules` (list, create, update, delete); schedules gained `holiday_region`

### Stage 7: release and branding
- Portable package: a ZIP with the `.exe` and the docs; no installer, no service, no firewall changes
- Rufus the capybara as app icon, in empty lists and on the "page not found" page
- Daily update check against the GitHub releases (can be turned off), shown on the dashboard
- Optional code signing in `build.ps1`
- Documentation: installation, Yealink setup, trunk examples, API

### Stage 6: dashboard, logs, settings, backup
- Dashboard, live log viewer, log levels at runtime
- Settings for system, users with roles, API keys and the TLS certificate
- Backups with schedule, GFS retention, encryption and targets local/SMB, SFTP and S3; restore with preview
- UI in ten languages, accessibility pass, Playwright browser tests

### Stage 5: provisioning, BLF, phonebook
- Yealink auto provisioning, plug and play, config editor with templates
- Line keys, BLF and MWI subscriptions, shared phonebook with import/export and VIP routing

### Stage 4: prompts, voicemail, queues, IVR
- Media engine in pure Go, system prompts in German and English, music on hold
- Voicemail with email, queues with agents, voice menus with a test call simulator

### Stage 3: groups, chains, call features
- Ring groups and ring chains, forwarding, pickup, blind and attended transfer

### Stage 2: trunks and routing
- SIP trunks with registration, outbound and inbound routes, schedules, dialing permissions

### Stage 1: SIP core and fail2ban
- Registrar, B2BUA for internal calls, RTP relay, codecs G.722/G.711/Opus, fail2ban

### Stage 0: foundation
- Single Go binary, SQLite, logging, i18n, Huma API with OpenAPI docs, login, API keys, events
