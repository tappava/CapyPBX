# Calls

The **Calls** page shows all calls of the whole PBX in one place: who called whom and when, whether somebody answered and how long they talked. The newest are at the top, and the list updates live.

![The call log](img/en-calls.webp "Filters at the top, search and period below, then the calls with result, duration and path through the PBX.")

<!-- keywords: call log, call list, call history, journal, recent calls, missed calls, CDR -->

## Filter and search {#filter}
<!-- keywords: missed, answered, inbound, outbound, internal, recorded, today, period, search -->

| Filter | Shows |
|---|---|
| **Active** | Calls that are running right now, see [Active calls](#laufend). |
| **All** | All finished calls. |
| **Missed** | Calls from outside that nobody answered. Callers on the [block list](security) do not count. If a mailbox picked up, the call counts as answered. |
| **Answered** | Calls that were answered. |
| **Inbound**, **Outbound**, **Internal** | Calls from outside, to the outside or between extensions. |
| **Recorded** | For administrators only: calls with a [recording](recording). |

The search field finds parts of numbers and names, for example `030` or "Miller". Spaces and dashes in numbers do not matter. Next to it you choose the period: today, the last 7 or 30 days, or everything.

> [!TIP]
> Filter, period and search are part of the page's address. So you can bookmark "Missed, today", for example.

At first the newest 100 calls appear. **Show more** loads more, up to 1000. Use the search and filters to find older ones.

## The columns {#spalten}
<!-- keywords: result, busy, no answer, cancelled, rejected, path, direction -->

- **From** and **To:** Name and number. Names come from the extension or the [phonebook](phonebook).
- **Result:** answered, busy, no answer, cancelled (the caller hung up first), rejected, failed or blocked.
- **Duration:** Talk time from the moment of answering.
- **Path:** The stations the call passed on its way through the PBX, for outside calls with the trunk in brackets.

Administrators have two buttons on the right: ▶ plays the recording, ⊘ puts an outside caller on the [block list](security).

## Active calls {#laufend}
<!-- keywords: hang up, end call, active calls -->

**Active** shows every running call with caller, target, state and duration. With **Hang up**, administrators and operators end a call at once. The button is missing for the view-only role.

## How to get here {#wege}

- From the sidebar with **Calls**.
- On the [overview](dashboard#kennzahlen) with the tiles **Calls now**, **Calls today** and **Missed today**. They open the list with the matching filter already set.
- On the [Extensions](extensions#details) page with **Show all** below the recent calls. Then you see only calls with this number.
