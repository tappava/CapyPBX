# Welcome to CapyPBX

CapyPBX is a complete phone system (PBX) for an office, practice or small business, in a single program. It connects your desk phones (mainly Yealink) with each other, with your phone provider and with the outside world. Everything is set up and operated here in the browser.

This help explains every page, every field and every feature. You can read it from front to back, [search](#suche) it, or use the **Help** button at the top right of every page to jump straight to the matching chapter.

> [!RUFUS]
> I'm Rufus, the PBX's capybara. Wherever I show up, there's a small tip from practice.

## What the PBX can do {#funktionen}
<!-- keywords: features, overview, capabilities, functions -->

| Area | What you do with it | Chapter |
|---|---|---|
| Extensions | Every person or phone gets an internal number, e.g. 101. With forwarding, dialing permissions, codecs and live status. | [Extensions](extensions) |
| Groups | Several phones ring together or one after another, e.g. "Sales". | [Groups](groups) |
| Call chains | A call moves on step by step, e.g. first reception, then sales, then voicemail. | [Call chains](chains) |
| Calls | All calls of the PBX in one place, with filters for missed, inbound and outbound calls. | [Calls](calls) |
| Queues | Callers wait with music and position announcements until someone is free. | [Queues](queues) |
| Conference rooms | Several callers talk with each other, with PIN, host and mute. | [Conference rooms](conferences) |
| Call parking | Put a call on a parking slot and take it on any phone. | [Call parking](groups#parken) |
| Voice menus | "For sales, press 1 …" with sub-menus and direct dialing. | [Voice menus](ivr) |
| Voicemail | Mailboxes with PIN, listening on the phone and delivery by email. | [Voicemail](voicemail) |
| Call recording | Automatic or on demand with `*1`, with announcement and automatic deletion. | [Call recording](recording) |
| Prompts & music | Upload your own prompts, record them on the phone or generate them from text, plus hold music. | [Prompts & music](audio) |
| Trunks & routing | Connection to the phone provider, outbound and inbound rules. | [Trunks](trunks), [Routing](routing) |
| Time control | Opening hours, public holidays and company holidays decide where calls go. | [Time control](timectl) |
| Phones | Yealink phones set themselves up, with keys, templates and firmware. | [Phones](phones) |
| Phonebook | Shared phonebook with caller names, speed dial and VIP routing. | [Phonebook](phonebook) |
| Security | Built-in protection against password guessing (fail2ban), block list for nuisance and anonymous callers. | [Security](security) |
| Log | Everything the PBX does, live and searchable. | [Log](logs) |
| On the phone | Forwarding, do not disturb, withholding the number and more by code, every code configurable. | [On the phone](phone-usage) |
| Settings | Network, users, API keys, codes, recording, certificate and backups. | [Settings](settings) |
| AI agents | AI programs query the PBX in the local network and, if you allow it, operate it (MCP). | [AI agents](agents) |

## How the PBX is built {#aufbau}
<!-- keywords: architecture, program, exe, database, browser -->

- **One program:** The whole PBX is a single file (`capypbx.exe` on Windows). There is no installer and no extra software. Details under [Installation & operation](installation).
- **Data in the `data` folder:** Database, recordings, logs, keys and backups live in one folder next to the program.
- **Operated in the browser:** You reach this interface at `http://<address-of-the-pc>:8080`. It works on a PC, tablet and phone.
- **Phones speak SIP:** The phones register with the PBX via SIP. Calls run through the PBX (RTP audio).
- **Everything is available through the API:** Other programs, such as a CRM, can control the PBX through the same interface this web UI uses. See [API](api). AI programs connect through the built-in MCP server, see [AI agents](agents).

## Who may do what? {#rollen}
<!-- keywords: roles, rights, permissions, administrator, operator, viewer, read only -->

Every login to the web interface has a role:

| Role | May |
|---|---|
| **Administrator** | everything: set up, change, delete, settings, users, backups |
| **Operator** | see everything and control calls (e.g. end calls, log agents in and out, listen to messages), but not set anything up |
| **Viewer** | read only |

Only administrators see the **Log** and **Settings** pages. The help is open to everyone. More under [Users & roles](users).

## Using the help {#suche}
<!-- keywords: search, find, using the help, keyboard shortcut, question mark -->

- **Search:** Type into the search field at the top. Results appear right away, sorted by relevance, with the matching section and a preview. You can search for terms from the interface ("forwarding", "queue"), for codes (`*97`) or for problems ("no audio"). [[Enter]] opens the first result, [[Esc]] clears the field.
- **Help for the current page:** Every page of the PBX has a **Help** button at the top right. It opens the chapter for exactly that page. Outside input fields the [[?]] key does the same.
- **Contents:** All topics are listed on the left, grouped by area. Longer chapters have an "On this page" box at the top right.
- **Enlarge pictures:** Click a screenshot to see it large.
- **Share links:** Every heading has its own address. Hover over it and click the `#`, and the link is in the address bar.

> [!NOTE]
> The manual is available in German and English so far. If the interface is set to another language, the help is shown in English.

## Where do I start? {#einstieg}

- New here? Read [First steps](firststeps). It goes in ten steps from the first start to the first outside call.
- Want to know how the interface works? See [Using the interface](interface).
- Something doesn't work? Look at [Troubleshooting](troubleshooting).
- A term is unclear? The [Glossary](glossary) explains SIP, trunk, BLF and more.
