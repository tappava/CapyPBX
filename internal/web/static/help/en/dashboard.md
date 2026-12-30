# Overview (dashboard)

The overview is the start page after signing in. It shows at a glance what is going on in the PBX right now. Everything updates live.

![The overview](img/en-dashboard.webp "Key figures at the top, active calls, recent calls and calls per hour in the middle, trunks and recent changes on the right.")

<!-- keywords: dashboard, start page, statistics, key figures, overview -->

## The key figures {#kennzahlen}

The tiles at the top can be clicked and lead to the matching page.

| Tile | Meaning |
|---|---|
| **Calls now** | Number of active calls, including those that are ringing or sitting in a queue or voice menu. Opens the [active calls](calls#laufend). |
| **Phones registered** | Registered extensions / all extensions. 6/8 means two extensions have no phone registered right now. |
| **Calls today** | All calls since midnight, below it the number answered. Opens today's [calls](calls). |
| **Missed today** | Calls from outside that nobody answered. Callers on the [block list](security) do not count. Opens today's [missed calls](calls#filter). Below it the average call duration (avg.). |
| **New messages** | Unheard messages on all mailboxes. |
| **Banned addresses** | IP addresses currently banned by the protection against password guessing. See [Security](security). |

## Active calls {#gespraeche}

The table shows every active call with caller, target, state (Ringing or On a call) and duration. External calls also show the trunk. You can end a call on the [Calls](calls#laufend) page.

## Recent calls {#letzte-anrufe}
<!-- keywords: call log, missed calls, history -->

The last eight finished calls of the whole PBX. **Show all** opens the full [call log](calls).

## Calls today per hour {#diagramm}

The bar chart shows how many calls started in each hour of today. This way you see the busy times.

## Trunks {#trunks}

Every trunk is listed with its status, for example **Registered** (green), **Failed** (red) or **No registration**. Details under [Trunks](trunks#status).

## Recent changes {#aenderungen}
<!-- keywords: audit, audit log, change log, who changed what -->

For administrators only: the latest entries of the audit log. Every entry shows who changed what and when, for example "admin update extension 105". Sign-ins and retrieving SIP credentials are recorded too. The API returns the full log at `/api/v1/audit`.

## Notice about new versions {#update}
<!-- keywords: update, new version, upgrade -->

If a newer version of the PBX is available, a notice with a link to the release appears at the top of the overview. The PBX downloads nothing by itself. How to update is described under [Installation & operation](installation#update); the check can be turned off under [Settings](settings#updates).

Below the title you also see the running version and how long the PBX has been running.
