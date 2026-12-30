# CapyPBX

A SIP PBX written in Go: **a single `.exe`**, built-in database, built-in web UI,
API-first. It targets Windows first and is built from day one to run on Linux and
macOS as well (pure Go, no CGO).

[Documentation](docs/README.md) · [Changelog](CHANGELOG.md)

## Why I made this

I have worked with a number of other phone systems, and the same things kept causing trouble
or simply annoyed me. CapyPBX grew out of that experience: it is the phone system the way I
imagine one. It was built with the help of AI.

## Contributing

It would be really cool if you want to join in. Just send a pull request, or make your own
changes and share them with everyone. Ideas and bug reports are welcome as
[issues](https://github.com/tappava/CapyPBX/issues).

## Tell me your story

I am always interested in how CapyPBX is used: where it runs, what you do with it and what
your experience has been, good or bad. Please tell me in an
[issue](https://github.com/tappava/CapyPBX/issues/new). If you have a cool story, I would love
to mention it on the CapyPBX website, so let me know whether that is fine with you.

## Getting started on a Windows PC

### 1. Install the prerequisites

1. **Go 1.26 or newer**: <https://go.dev/dl/> → run the Windows installer (`.msi`).
   Then open a **new** PowerShell and check: `go version`
2. **Git**: <https://git-scm.com/download/win> (the default options are fine).
3. Optional: **VS Code** with the Go extension, or GoLand.

A C compiler is **not** needed (the SQLite library is pure Go).

### 2. Get the code

```powershell
git clone https://github.com/tappava/CapyPBX.git
cd capypbx
```

### 3. Build

In PowerShell in the project folder:

```powershell
.\build.ps1            # runs the tests, builds bin\capypbx.exe and the portable
                       # package bin\CapyPBX-<version>-windows-x64.zip
.\build.ps1 -SkipTests # build only
.\build.ps1 -All       # also Linux and macOS builds
```

Or by hand:

```powershell
go test ./...
go build -o bin\capypbx.exe .\cmd\capypbx
```

If PowerShell blocks scripts, run once:
`Set-ExecutionPolicy -Scope CurrentUser RemoteSigned`.

On Linux/macOS use `make test`, `make build` or `make all`.

### 4. Start

Double-click `bin\capypbx.exe` or run in PowerShell:

```powershell
.\bin\capypbx.exe
```

On the **first start**

- the folder `data\` is created next to the `.exe` (database, logs, keys),
- the login **admin** is created with a random password. It is shown in the console
  and stored in `data\ADMIN-PASSWORD.txt` (delete it after the first login),
- Windows may ask whether the program may use the network ("Allow access" for private
  networks). The PBX does not change the firewall itself; see
  [docs/installation.md](docs/installation.md#firewall) for the ports,
- the browser opens <http://localhost:8080>.

Then available:

| What | Address |
|---|---|
| Web UI | <http://localhost:8080> |
| API docs (interactive) | <http://localhost:8080/api/docs> |
| OpenAPI file | <http://localhost:8080/api/openapi.json> or `.yaml` |
| SIP | UDP and TCP port 5060, TLS port 5061 |
| RTP (audio) | UDP 10000 to 10999 |

Stop with **Ctrl+C** in the console window.

Another data directory: `capypbx.exe -data D:\CapyPBX`

### 5. Run it permanently

CapyPBX is portable: no installer and no service. Copy the folder anywhere (e.g.
`D:\CapyPBX`) and start `capypbx.exe`; the data stays in `data\` next to it. To start
it automatically, put a shortcut into the startup folder (`Win+R` → `shell:startup`) or create a
task in the Task Scheduler ("At startup", "Run whether user is logged on or not").

### 6. Register a Yealink phone

1. In the web UI, go to **Extensions → New extension** and create e.g. `101`.
   The SIP credentials are shown afterwards (and later via "SIP credentials").
2. In the Yealink web interface under **Account → Register**:
   - Register name, user name: `101`
   - Password: the password shown
   - SIP server 1: IP address of the PC, port 5060, transport UDP (or TCP; for TLS use port 5061
     and turn off "Only Accept Trusted Certificates" under Security, because the PBX creates a
     self-signed certificate)
3. Set up a second phone with `102` the same way. Then call `102` from `101`.
   The status in the list changes live: Idle → Ringing → In call → Idle.

**Testing fail2ban:** register a phone with a wrong password. After 5 failed attempts within
10 minutes the IP is banned and listed under **Security**. Note: if the office LAN is on the
allowlist, nothing there is ever banned (by design). Loopback (127.0.0.1) is never banned.

### 6b. Connect a provider

1. **Trunks & routing → New trunk:** enter server, user name and password from the provider's
   documents. Examples:
   - Telekom (DeutschlandLAN/MagentaZuhause): server `tel.t-online.de`, user name = number
     with area code (`030123456`), auth name = email/login name, domain `tel.t-online.de`.
   - sipgate: server `sipgate.de`, user name = SIP ID (`1234567e0`).
   - PBX trunk line (SIP trunk): also enter the **base number** (`+49 30 123456`). Then
     `...123456-25` automatically rings extension `25` when no route matches.
2. After saving, the PBX registers. The status changes live to **Registered** (green) or
   **Error** (red, with the provider's response). "Test" registers again immediately.
3. Create an **outbound route**: prefix `0`, choose the trunk. Then dial `0` + number on the phone,
   e.g. `0` `0171 1234567` or `0` `123456` (local call; enter the area code in the trunk).
   Emergency numbers `110`/`112` work without the prefix too.
4. Create an **inbound route**: number `*` (everything else) → extension `101`. Optionally pick a
   schedule (e.g. "1-4 08:00-17:00; 5 08:00-13:00") and a target outside of hours.
   For more, use the **Time control** page: schedules with the public holidays of a state
   (e.g. Bavaria) and closed-day ranges (`12-24..01-01`), and rules that send calls for an
   inbound route, group or chain somewhere else while a schedule is closed (or open), for
   example to the night group, a queue or a voicemail box during company holidays.
5. Dialing permissions and "outbound caller number" are in the extension dialog.

**Network:** for calls over the internet the router must forward UDP 5060 and the RTP ports
10000–10999 to the PC (or the provider must get through via the registration), and
`sip.external_ip` in the configuration should contain the public IP.
Incoming calls are only accepted from the provider's IP addresses (the PBX remembers the
addresses from DNS and from the registration). For problems set `"sip":"debug"`.

### 6c. Groups, chains, transfer

1. **Groups & chains → New group:** e.g. "Sales", number `600`, members 102 and 103.
   Call `600`: both ring, whoever answers first gets the call.
2. **New ring chain:** e.g. "Reception" with the steps 101 (15 s) → group Sales (30 s) →
   group Back office with "previous steps keep ringing". The preview explains in plain language
   what happens. Point an inbound route to "Chain: Reception" under **Trunks & routing**, or call
   the chain internally via its number.
3. **Forwarding** is in the extension dialog (number as dialed on the phone, external with `0`).
4. **Pickup:** while 102 is ringing, dial `**102` on 103 (or `*8` for your own group).
   On a Yealink this can be stored as a speed dial key.
5. **Transfer:** press "Transfer" on the Yealink during a call, dial the target and
   - press "Transfer" immediately (blind): the target rings, the caller hears hold music. If nobody
     answers, it rings back at the transferring phone.
   - talk to the target first, then press "Transfer" (attended): caller and target are connected.

### 6d. Prompts, voicemail, queues and IVR menus

Feature codes:

| Code | Function |
|---|---|
| `*97` | Check your own voicemail (`*97800` checks mailbox 800); PIN if one is set |
| `*98` | Record a prompt on the phone (`*98` + prompt ID, then follow the menu) |
| `*45` / `*46` | Log in to / out of all your queues as an agent |
| `*47` | Toggle pause for all your queues |
| `*8`, `**101` | Call pickup |
| `*21`, `*61`, `*67` + target | Forward always, on no answer, when busy (the code alone turns it off) |
| `*76` | Do not disturb on/off |
| `*31` + number, `*32` | Withhold your number for one call, or permanently on/off |
| `*30` | Block the last outside caller |
| `70`, `71`–`79` | Park a call (transfer to 70), take it from a slot |
| `*1` during a call | Start, pause and resume a recording (if allowed) |

All star codes can be changed or switched off under **Settings → Codes**.

1. **Prompts & music:** create a prompt (e.g. "Main menu greeting") and give it a file per
   language: upload WAV/MP3 (converted to 16 kHz mono), record it on the phone with `*98<ID>`,
   or generate it from text. Text-to-speech uses the speech engine built into Windows
   (on Linux `pico2wave` or `espeak-ng` if installed); nothing is sent to the internet.
   Playlists for music on hold can shuffle and play an interjection prompt every n seconds.
   Without a playlist the built-in melody plays.
2. **Hold:** press "Hold" on the phone. The other party hears music on hold until you resume.
3. **Voicemail:** give an extension a voicemail box (rings after "no answer" if no forwarding
   matches) or create a standalone mailbox with its own number (e.g. `800` for support). New
   messages switch on the message waiting lamp and can be sent by email (configure the mail
   server on the **Voicemail** page, "Test email" checks it).
4. **Queues:** e.g. "Support", number `650`, agents 102 and 103, maximum wait 60 s, overflow to
   mailbox 800. Callers hear the greeting, their position and music. Agents log in/out with
   `*45`/`*46`, pause with `*47`, or from the page. The page shows waiting callers live and the
   service level.
5. **IVR menus:** e.g. "Main menu", number `500`: key 1 → extension 101, key 2 → queue Support,
   key 9 → English. With "direct dial" callers can dial an extension number directly. The test
   call simulator on the page plays through the menu with given inputs, without a phone.
   Point an inbound route to the IVR menu to use it for outside callers.

### 6e. Phones, templates and phonebook

1. **Let the phones find the PBX:** on the **Phones** page copy the provisioning address
   (`http://<pbx>:8080/prov/<token>/`) and set it as **DHCP option 66** in the router, or enter it
   on the phone under *Settings → Auto Provision → Server URL*. Phones on the same network also find
   the PBX without that via plug and play (SIP multicast to 224.0.1.75). A factory-reset phone then
   shows up in the list as "not assigned".
2. **Assign:** "Edit" → pick the extension. Within two minutes the phone fetches its account, codecs,
   line keys, phonebook and time settings and registers. Phones can also be added in advance by
   MAC address. "Reload configuration" (⟳) and "Restart" (⏻) send a SIP check-sync to the phone.
3. **Config editor:** "Configuration" opens an editor for your own Yealink settings
   (`key = value`, one per line) with a live preview of the exact file the phone downloads; your
   lines are highlighted. There are five layers, later ones override earlier ones:
   *all models* → *model* (e.g. T46U) → *template of the extension* → *template of the phone* →
   *the single phone*.
4. **Templates:** named sets of keys and settings (e.g. "Reception" with status keys for all
   colleagues, a voicemail key, a bigger font and German menus). The **Keys** tab draws the phone's
   keys like on the device (pages of ten, sized for a chosen model); click a key to set its type,
   target and label, drag to swap two keys, and the preview shows the result live. "Copy"
   duplicates a template (or the settings of a model). Assign a template to **extensions** (it
   follows the person to every phone, including a new one) or to single **phones**. Changes reach
   the assigned phones right away (check-sync).
5. **Line keys:** on the **Extensions** page select a user → "Line keys". The same key editor shows
   the keys of the person's template dashed; an own assignment overrides a template key, "Empty"
   hides it. Key types: own line, status key (BLF: lights up when a colleague is on the phone, a
   press calls them, picks up while they ring (`**101`) or transfers the current call), speed dial,
   voicemail, do not disturb, group pickup, transfer, hold, conference, call forwarding, phonebook
   and call history. "Suggest from groups" fills in the colleagues from your groups.
6. **Phonebook:** import a CSV (comma or semicolon, German or English headers, e.g. exported from
   Outlook) or vCard file, or add contacts by hand. The phones show the phonebook under
   *Directory → CapyPBX*, inbound calls show the contact's name, `*0` + speed dial
   (e.g. `*012`) calls a contact from any phone, and a **VIP** contact goes straight to a chosen
   target (e.g. the boss's mobile number) instead of the normal inbound routes.
7. **Firmware:** upload the `.rom` file per model on the **Phones** page; phones of that model
   update on their next download.

The phones' web interface is protected with a random admin password shown on the **Phones** page.

### 6f. Settings and backup

1. **Dashboard** is the start page: calls today, a 24-hour chart, registered phones, active calls,
   trunk status and the latest changes. The tiles
   open the matching list on the **Calls** page: the call log of the whole PBX with filters and search.
2. **Logs** shows the last 5000 log lines live; filter by level, area or text, export the view,
   download the daily files, and change the log level per area without a restart.
3. **Settings → System** edits `capypbx.json` (ports, web address, log retention). Changes
   that need it are applied with "Restart" from the page.
4. **Settings → Users**: roles *admin* (everything), *operator* (read and control calls),
   *viewer* (read only). The last admin cannot be deleted or demoted.
5. **Settings → Certificate**: upload your own certificate and key (PEM) for SIP-TLS, or go back to
   the self-signed one.
6. **Settings → Backup**: set the daily time, retention (e.g. 7 daily, 4 weekly, 6 monthly) and
   targets. A network share is a local target with a UNC path (`\\nas\backup\pbx`; the Windows user
   account needs write access). SFTP learns the server's host key on the first connection and
   checks it afterwards. S3 works with AWS and compatible storage (MinIO, Wasabi, Backblaze;
   enable "path style" for MinIO). Without targets backups go to `data\backups`.
   **Encryption:** if you set a password, keep it safe. Without it an encrypted backup cannot be
   restored.
7. **Restore:** pick a backup in a target's file list or upload a `.tfabak` file. The PBX shows what
   the backup contains first; "Apply" stages it and restarts. The replaced files are kept in
   `data\before-restore-<time>`.

### 7. Configuration

`data\capypbx.json` (created on first start):

```json
{
  "http": { "listen": ":8080" },
  "sip": {
    "realm": "capypbx",
    "listen": ":5060",
    "tls_listen": ":5061",
    "tls_cert": "",
    "tls_key": "",
    "external_ip": ""
  },
  "rtp": { "port_min": 10000, "port_max": 10999 },
  "log": { "levels": { "default": "info" }, "retention_days": 30, "console": true },
  "default_language": "de"
}
```

- `external_ip`: public IP when phones connect from outside (e.g. home office).
  Empty = the PBX picks the matching local IP per peer.
- `log.levels`: e.g. `{"default":"info","sip":"debug"}` for detailed SIP logs.
  Can be changed at runtime via `PUT /api/v1/logs/levels`.
- Logs: `data\logs\capypbx.log`, rotated at midnight to
  `capypbx-YYYY-MM-DD.log.gz`.
- `default_language`: language of the web UI login page and of the prompts for outside callers.

**Important for backups:** `data\master.key` encrypts the SIP and trunk passwords. Without this
file the passwords in the database can no longer be read.

---

## Using the API

The web UI uses the same API as any other software. For your own programs:

1. Create an API key: log in to the web UI, then open <http://localhost:8080/api/docs> in the
   same browser → **API keys → Create API key** → "Try it" with e.g.
   `{"name":"Desktop app","scopes":["read"]}`. The key (`tfa_...`) is shown only this once.
   Or use **Settings → API keys** in the web UI.
   Permissions: `read` (read everything), `calls` (control calls), `admin` (everything).
2. Call with the header `Authorization: Bearer tfa_...`:
   ```powershell
   curl.exe -H "Authorization: Bearer tfa_xxxx_yyyy" http://localhost:8080/api/v1/extensions
   ```
3. Live events: WebSocket `ws://localhost:8080/api/v1/events?api_key=tfa_...`
   (filter: `&types=extension.status,call.*`).

A ready-made client (C#, TypeScript, Go …) can be generated from
<http://localhost:8080/api/openapi.json>, e.g. with `openapi-generator` or NSwag.

---

### AI agents

Claude Code, Claude Desktop, Codex and other MCP clients in the local network can read the PBX and,
if you allow it, operate it: **Settings → AI agents**. It is off by default and never reachable from
the internet. See [docs/agents.md](docs/agents.md).

## Project layout

```
cmd/capypbx/            entry point (flags, commands)
internal/app/           wires everything up, start/stop, TLS certificate, first admin
internal/config/        data/capypbx.json
internal/logging/       slog with a level per area, daily rotation + gzip
internal/i18n/          language files locales/*.json, check for missing texts
internal/store/         SQLite (modernc, no CGO), migrations in migrations/*.sql
internal/secret/        AES-GCM for passwords that are needed in plain text
internal/auth/          admin logins, sessions, API keys, permissions
internal/events/        event bus (live status, calls, bans, voicemail, queues)
internal/api/           REST API with Huma → OpenAPI + /api/docs, WebSocket /api/v1/events
internal/mcp/           access for AI agents (MCP) in the local network: tools, approval, undo
internal/security/      fail2ban
internal/sip/           registrar, digest auth, B2BUA (call.go), ringing of groups/chains/forwarding (ring.go),
                        pickup and transfer (transfer.go), trunks (trunk.go), routing (route.go),
                        calls answered by the PBX itself (local.go, voicemail.go, queue.go, ivr.go)
internal/media/         media engine: codecs, WAV/MP3 decoding, playback, recording, DTMF, playlists
internal/prompts/       built-in system prompts (G.722, DE/EN), AI-generated voices, see tools/promptgen
internal/tts/           text-to-speech via the operating system
internal/mail/          SMTP for voicemail emails
internal/provision/      Yealink configuration files, remote phonebook, provisioning over HTTP
internal/phonebook/      CSV/vCard import and export, caller number matching, dial strings
internal/dialplan/      numbers: kinds (mobile/international/...), prefix routing, formats, schedules
internal/holidays/      public holidays by region (German states, Austria, Switzerland)
internal/rtp/           RTP/RTCP relay with NAT detection, port allocation, local side for prompts
internal/platform/      opening the browser (per operating system)
internal/web/static/    web UI (HTML/CSS/JS without a build step, embedded via go:embed)
internal/web/static/help/  built-in manual: topics.json, help/{de,en}/*.md, screenshots in help/img
tools/licenses/         collects the licence texts of all libraries (THIRD-PARTY-LICENSES.txt)
tools/helpshots/        regenerates the manual's screenshots with demo data and simulated phones
```

Rules for every new feature:

- **API-first:** every feature gets an endpoint under `/api/v1` (Huma, typed inputs and outputs).
  The web UI has no special access.
- **No UI text in code:** all texts live in `internal/i18n/locales/de.json` and `en.json`.
  `go test ./internal/i18n` fails when a key is missing or a placeholder differs, and checks
  that every key used in the web UI exists.
- **Database:** new tables/columns only as a new file `internal/store/migrations/000N_name.sql`
  (never change old migrations). Every table has `id`, `created_at`, `updated_at`.
- **Changes** to the configuration go to the audit log (`a.audit(...)` in the API).
- **Pure Go:** no library with CGO, so that `GOOS=windows go build` works everywhere.
- **English** for code, comments, log messages, docs and commit messages. The product name
  stays "CapyPBX"; the UI is multilingual.

### Tests

```powershell
go test ./...          # everything
go test -race ./...    # with the race detector (needs a C compiler on Windows)
go test ./internal/sip -run TestInternalCall -v
```

Tests and builds run locally; the repository deliberately has no CI workflows.

`internal/sip/integration_test.go` starts a real PBX on 127.0.0.1 and two simulated phones:
registration with digest, call with codec negotiation (G.722/PCMA), audio through the RTP relay,
live status events, hangup, call log. `internal/sip/trunk_test.go` simulates a provider with
digest authentication: registration, outbound call (number format, caller ID), inbound call via
an inbound route, rejection without dialing permission. `internal/sip/group_test.go` plays through
ring group, chain with "keeps ringing", forwarding, pickup, blind and attended transfer with three
phones. `internal/sip/stage4_test.go` plays through prompts, queues and voicemail: a caller presses 2 in the
main menu, lands in the support queue, hears their position and music, overflows to voicemail,
leaves a message that arrives by email; plus an agent answering from the queue and music on hold.
`internal/sip/stage5_test.go` covers provisioning, busy lamps and the phonebook: a factory-new phone asks via plug
and play and gets the provisioning URL, a BLF subscriber sees a colleague go idle → ringing (with
the caller) → busy → idle, the message waiting subscription works, `*0` speed dial reaches a
contact, an inbound trunk call shows the phonebook name and a VIP caller skips the routes.
`internal/api/provisioning_test.go` downloads the configuration like a phone and checks the
override layers, template copies, the editor preview and the phonebook import/export.
`SIP_TEST_LOG=1` adds the SIP log.

**Browser tests** (`tests/ui`, Playwright, needs Node.js and Go): they start a fresh PBX on
127.0.0.1:28080 with an empty data folder and click through the web UI. Every page is opened
without script errors and checked with axe-core (WCAG 2 A/AA), every language is loaded and
checked for untranslated keys, and a few flows run end to end (extension, contact, viewer role,
backup).

```powershell
cd tests\ui
npm install
npx playwright install chromium   # once
npx playwright test               # or: npm test
```

### Built-in help

The web UI has a manual under **Help** (sidebar), in German and English; other UI languages
show the English one. Every page has a **Help** button (or the `?` key) that opens the matching
chapter, and the manual has its own full-text search.

- Content: one Markdown file per topic in `internal/web/static/help/de/` and `.../en/`, the order
  and groups in `help/topics.json`. Both languages use the same section anchors (`## Title {#anchor}`)
  so links work in both. Supported: tables, lists, code, `![alt](img/de-x.webp "caption")`,
  links `[text](topic#anchor)`, callouts `> [!NOTE]`/`[!TIP]`/`[!WARNING]`/`[!RUFUS]`, keys
  `[[Enter]]` and hidden search words `<!-- keywords: … -->`.
- When a UI label changes, update the help text in both languages.
- Screenshots: `node tools/helpshots/shoot.mjs [de en]` builds the PBX into a temporary folder,
  fills it with demo data through the API, registers simulated phones (`tools/helpshots/fakephones`)
  and saves WebP screenshots to `help/img/` (needs Node.js with Playwright and Chromium).
- `tests/ui/specs/help.spec.js` opens every topic in both languages, checks images and links,
  the search and the Help button.

### Web UI

The web UI deliberately has no build step (plain HTML/CSS/JS in `internal/web/static/`), so that
`go build` alone is enough.

---

## Next steps

1. **Test with real Yealink phones**: two phones call each other internally in
   G.722 with live status; failed attempts lead to a ban; a call runs through a four-step chain
   exactly as in the preview; attended transfer and pickup; hold music, voicemail with MWI,
   queue and IVR menu. For problems set `"sip":"debug"` in `log.levels` and check
   `data\logs\capypbx.log`.
2. **Test with a real provider**: registration, outbound and inbound calls, caller number
   shown at the callee. Typical pitfalls: wrong auth name, a router with "SIP ALG" (turn it off),
   missing port forwarding for RTP (no audio). Early media from the provider (183 with audio) is
   not passed through yet.
3. Open items: "do not disturb" with a schedule. **Test the new telephony features with real phones:**
   feature codes, block list, parking with park keys, recording (`*1` needs RFC 2833 DTMF) and a
   conference with three phones.
4. **Test provisioning with real Yealink phones:** factory reset, DHCP option 66, assign, BLF lamps,
   phonebook and firmware update.
5. **Test backups** against a real SFTP server and an S3 bucket, and a restore on a second PC.
6. **Translations:** the new UI languages were translated without a native speaker review; corrections are welcome
   (`internal/i18n/locales/<lang>.json`). Voice prompts exist in German and English only.
7. **Releases:** raise `Version` in `internal/app/app.go` and `CHANGELOG.md`, tag the commit (`v1.0.1`), build
   the ZIP with `.\build.ps1` (after a dependency change first `go run ./tools/licenses > THIRD-PARTY-LICENSES.txt`) and attach it to a GitHub release. The update check in the PBX reads the
   latest GitHub release.
8. Later: ready-made builds for Linux and macOS (already compile with `make all`).

---

## Licence

CapyPBX is under the [MIT License](LICENSE). The licences of the libraries it contains are in
[THIRD-PARTY-LICENSES.txt](THIRD-PARTY-LICENSES.txt), which is also part of every download.

Yealink is a trademark of its owner. CapyPBX is an independent project, not affiliated with or
endorsed by Yealink.
