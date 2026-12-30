# Installation on Windows

CapyPBX is a single portable program. It runs on Windows 10/11 and Windows Server 2016
or newer, without other software and without installing anything. A small PC or a virtual
machine is enough for an office.

## Start

1. Unpack `CapyPBX-<version>-windows-x64.zip` into a folder, e.g. `D:\CapyPBX`.
2. Double-click `capypbx.exe`. A console window shows the address and the browser opens
   <http://localhost:8080>. The data (database, logs, keys, backups) is created in `data\`
   next to the `.exe`.
3. Log in as `admin`. The first password is shown in the console and stored in
   `data\ADMIN-PASSWORD.txt`. Change it under **Settings → Users**, then delete the file.

The PBX runs as long as the window is open (stop with Ctrl+C). Another data folder:
`capypbx.exe -data E:\pbx-data`.

**Updates:** stop the program, replace `capypbx.exe` with the new one, start it again. The
data stays. The dashboard shows when a new version is out (Settings → System → Updates, can be
turned off).

**Start automatically:** put a shortcut to `capypbx.exe` into the startup folder
(`Win+R` → `shell:startup`), or create a task in the Task Scheduler with the trigger "At startup"
and "Run whether user is logged on or not".

## Firewall

The PBX does not change the Windows firewall. When Windows asks on the first start, allow access
for private networks, or create inbound rules yourself (PowerShell as administrator):

```powershell
$exe = "D:\CapyPBX\capypbx.exe"
New-NetFirewallRule -DisplayName "CapyPBX" -Direction Inbound -Program $exe -Action Allow -Profile Private,Domain
```

Ports, if you prefer port rules or need router forwarding:

| What | Port | Needed for |
|---|---|---|
| Web UI and API | TCP 8080 | browser, phones' provisioning |
| SIP | UDP and TCP 5060 | phones, provider |
| SIP over TLS | TCP 5061 | phones with TLS (optional) |
| Audio (RTP) | UDP 10000–10999 | every call |
| Plug and play | UDP 5060 multicast 224.0.1.75 | phones finding the PBX on their own |

Give the PC a fixed IP address (DHCP reservation in the router). For a provider: turn off
"SIP ALG" in the router. Behind NAT with phones outside the office, enter the public IP under
**Settings → System**.

Ports and other basics can be changed under **Settings → System**; some changes need a restart,
which the page offers. The configuration file is `data\capypbx.json`.

## First steps

1. **Extensions → New extension** for every user (e.g. 101, 102 …).
2. Connect the phones, see [Yealink phones](yealink.md).
3. Connect your provider, see [Trunks](trunks.md).
4. **Settings → Backups**: pick a target (e.g. a network share) and turn on the daily backup.

## Troubleshooting

- **Logs** page: everything the PBX does, filterable. For phone or provider problems set the
  area `sip` to *debug* (Logs → Detail levels) and try again.
- The log files are in `data\logs` (one per day).
- Phones or the provider cannot reach the PBX: check the firewall rules above.
- Locked out after failed logins? Bans are listed under **Security**. From the PBX itself
  (127.0.0.1) you are never banned.
