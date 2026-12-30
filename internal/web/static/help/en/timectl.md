# Time control

With time control, calls go elsewhere depending on time of day, weekday, public holiday or date range. Typically: after closing time and on public holidays the main number goes to voicemail, during company holidays to the on-call mobile, and the "Sales" group only rings during office hours.

![Time control](img/en-timectl.webp "On the left the rules and the public holidays of a region, on the right the schedules with their current state.")

<!-- keywords: opening hours, office hours, closing time, night mode, day/night, public holidays, company holidays, vacation, weekend, schedule, calendar -->

Time control has two parts:

1. **Schedules** describe when you are "open".
2. **Rules** say where calls go while a schedule is closed (or open).

## Schedules {#zeitplaene}
<!-- keywords: schedule, opening time, weekdays, time, closed days, time zone -->

The schedules are on the right of the page with their state right now (**open** or **closed**). **Add** creates a new one.

![Edit schedule](img/en-schedule-dialog.webp "Opening hours, public holidays of a state and your own closed days.")

| Field | Meaning |
|---|---|
| **Name** | For example "Office hours". |
| **Time zone** | For example `Europe/Berlin`. Daylight saving time is handled automatically. |
| **Opening hours** | Weekdays and times, see below. |
| **Public holidays** | A region: Germany nationwide, one of the 16 German states, Austria or Switzerland. You are closed on these holidays. |
| **Closed days** | Your own closed days and periods, see below. |

### Writing opening hours {#oeffnungszeiten}

Days as numbers: `1` = Monday … `6` = Saturday, `0` = Sunday. A range with a hyphen, followed by the time from–to. Separate several entries with `;`.

| Entry | Meaning |
|---|---|
| `1-5 08:00-17:00` | Monday to Friday 8 am to 5 pm |
| `1-4 08:00-17:00; 5 08:00-13:00` | Mon–Thu until 5 pm, Friday until 1 pm |
| `1-5 08:00-12:00; 1-5 13:00-17:00` | with a lunch break |
| `6 09:00-12:00` | Saturday morning |
| `0-6 00:00-23:59` | always open (useful for schedules that only hold holidays) |

If the PBX doesn't understand an entry, it tells you which one, with an example. Without opening hours a schedule is never open.

### Writing closed days {#schliesstage}
<!-- keywords: bridge day, Christmas, New Year's Eve, company holidays, stocktaking -->

| Entry | Meaning |
|---|---|
| `12-24` | every year on 24 December |
| `2026-04-03` | once, on this day |
| `12-24..01-01` | every year from 24 December to 1 January (across the new year) |
| `2026-08-03..2026-08-21` | once, during this period, for example company holidays |

Separate several entries with commas, semicolons or spaces. Closed days apply in addition to the public holidays.

### Looking up public holidays {#feiertage}

Below the rules, the **Public holidays** card shows all holidays of a region and year with their dates. The PBX calculates them itself, including movable holidays such as Easter, Whitsun or Corpus Christi and regional ones such as the Day of Repentance and Prayer in Saxony.

## Rules {#regeln}
<!-- keywords: rule, redirect, night mode, time rule, divert -->

**New rule** opens the dialog:

![Edit time rule](img/en-timerule-dialog.webp "A rule applies to a route, group or chain and redirects while its schedule is closed.")

| Field | Meaning |
|---|---|
| **Applies to** | An inbound route, a group or a call chain. |
| **Schedule** | Which schedule decides. |
| **Redirect when** | "the schedule is closed" (typical) or "the schedule is open" (for example for a holiday schedule that is only "open" during the holidays). |
| **Redirect to** | Extension, group, chain, queue, voice menu, voicemail or external number. |
| **Order** | If several rules apply to the same thing, the one with the lower number is checked first. |
| **Note** | For example "Company holidays". |
| **Active** | Off: the rule is ignored. |

For every rule the list shows whether it is **active now** (redirecting right now), **waiting** or disabled.

### How it is decided {#ablauf}

1. A call arrives at an inbound route, group or chain.
2. The PBX checks its rules in the set order.
3. The **first matching rule wins**: the call goes to its target.
4. If no rule matches, everything runs as usual.

A rule cannot redirect to the thing it belongs to.

## Schedule directly on the inbound route {#route}

For the simplest case you don't need a rule: every [inbound route](routing#eingehend) has its own **Schedule** and **Outside hours** fields. Rules are useful when you want to tell several cases apart (closing time, company holidays, on-call service) or control groups and chains.

## Examples {#beispiele}

**Closing time and public holidays to voicemail:**

1. Schedule "Office hours": `1-4 08:00-17:00; 5 08:00-13:00`, public holidays Bavaria, closed days `12-24..01-01`.
2. Rule: applies to "Inbound route: Reception", schedule "Office hours", redirect when closed, to "Voicemail Reception".

**Company holidays to a mobile:**

1. Schedule "Company holidays": opening hours `0-6 00:00-23:59`, closed days `2026-08-03..2026-08-21`.
2. Rule: applies to the route "Reception", schedule "Company holidays", redirect when closed, to the external number `00170 1234567`, order 1 (before the closing time rule).

**Sales only during office hours:**

Rule: applies to "Group: Sales", schedule "Office hours", redirect when closed, to the queue "Support" or to voicemail.

> [!RUFUS]
> Test new rules once with a call from your mobile. The list shows right away which rule is active.
