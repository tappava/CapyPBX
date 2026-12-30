# Installation & operation

The PBX is a single program, `capypbx.exe`. It needs no installation and no other software. A small PC or a virtual machine is enough for an office.

<!-- keywords: install, installation, Windows, server, system requirements, hardware, exe, start, stop, operation, data folder -->

## Requirements {#voraussetzungen}

- Windows 10 or 11, or Windows Server 2016 and newer, 64-bit.
- A computer that runs all the time. The PBX hardly needs any computing power; a simple mini PC is enough.
- A **fixed IP address** on the network (set it as a DHCP reservation in the router). Otherwise the phones may not find the PBX after the router restarts.
- For outside calls: a SIP account with a phone provider, see [Trunks](trunks).

## Start and stop {#starten}
<!-- keywords: double click, console, window, Ctrl+C, data folder, -data -->

1. Unpack the PBX into a folder, for example `D:\CapyPBX`.
2. Double-click `capypbx.exe`. A console window shows the address, and the browser opens `http://localhost:8080`.
3. On the first start, the password for `admin` is shown in the window and in `data\ADMIN-PASSWORD.txt`. Continue with [First steps](firststeps).

The PBX runs as long as the window is open. Stop it with [[Ctrl]]+[[C]] in the window or by closing the window. Ongoing calls are dropped.

All data is in the `data` folder next to the `.exe`:

| What | Where |
|---|---|
| Database (all settings, prompts, messages) | `data\capypbx.db` |
| Basic settings (ports etc.) | `data\capypbx.json` |
| Master key for stored passwords | `data\master.key` |
| Log files | `data\logs` |
| Backups (built-in folder) | `data\backups` |
| Firmware for phones | `data\firmware` |

You choose another data folder when starting: `capypbx.exe -data E:\pbx-data`.

> [!WARNING]
> Without `master.key` the stored passwords (SIP, trunks, backup targets) can no longer be read. Never delete the file, and only copy the data folder as a whole. The easiest way to save everything is the built-in [backup](backups).

## Start automatically with Windows {#autostart}
<!-- keywords: autostart, service, task scheduler, at startup, boot, shell:startup -->

Two ways:

- **Simple:** [[Win]]+[[R]], type `shell:startup`, and put a shortcut to `capypbx.exe` into the folder that opens. The PBX starts when a user signs in.
- **Without signing in (recommended for servers):** Create a task in the **Task Scheduler**: trigger "At startup", action "Start a program" with `capypbx.exe`, set "Start in" to the PBX's folder, and choose "Run whether user is logged on or not". Under Settings, turn off "Stop the task if it runs longer than".

## Firewall and router {#firewall}
<!-- keywords: firewall, Windows firewall, ports, open port, port forwarding, router, Fritzbox, SIP ALG, NAT, allow -->

The PBX does not change the Windows firewall. If Windows asks on the first start, allow access for **private networks**. Or create the rule yourself (PowerShell as administrator):

```
$exe = "D:\CapyPBX\capypbx.exe"
New-NetFirewallRule -DisplayName "CapyPBX" -Direction Inbound -Program $exe -Action Allow -Profile Private,Domain
```

These are the ports the PBX uses (can be changed under [Settings](settings#netzwerk)):

| What | Port | Needed for |
|---|---|---|
| Web UI and API | TCP 8080 | browser, phones fetching their configuration |
| SIP | UDP and TCP 5060 | phones, phone provider |
| SIP over TLS | TCP 5061 | phones with encryption (optional) |
| Audio (RTP) | UDP 10000–10999 | every call |
| Plug and play | UDP 5060, multicast 224.0.1.75 | phones finding the PBX on their own |

For phones on your own network and a provider the PBX registers with, you **don't** need to forward anything in the router. Forwarding is only needed for phones outside the office (home office). Then also enter the **Public IP address** under [Settings](settings#netzwerk).

> [!TIP]
> Turn off "SIP ALG" (on some routers "SIP helper") in the router. This function alters SIP messages and is a common cause of one-way audio and dropped calls.

## Update to a new version {#update}
<!-- keywords: update, upgrade, new version -->

1. Under [Settings → Backups](backups#jetzt), **Back up now**.
2. Stop the PBX.
3. Replace `capypbx.exe` with the new file. The `data` folder stays as it is.
4. Start the PBX again. It makes any needed database changes itself when it starts.

The [overview](dashboard#update) shows whether there is a new version. The phones stay set up during the update and register again by themselves after the start.

## Moving to another PC {#umzug}
<!-- keywords: move, new server, migrate, replace hardware -->

The easiest way is a backup: back up the old PBX, start the PBX on the new PC and restore the backup there. See [Restore](backups#wiederherstellen). Alternatively stop the old PBX and copy the whole folder including `data`.

If the new PC gets the old one's IP address, phones and provider find it without any further change.
