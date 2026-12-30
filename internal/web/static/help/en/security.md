# Security & bans

A phone system on the network gets attacked. On the internet, programs try passwords for SIP accounts around the clock to make calls at someone else's expense. That's why the PBX has built-in protection (like the well-known program fail2ban): whoever enters a wrong password too often is banned for a while.

![The Security page](img/en-security.webp "Banned addresses at the top, the rules and the allow list below.")

<!-- keywords: fail2ban, ban, banned, IP blocked, attack, hacker, brute force, password guessing, block, blacklist, whitelist, allowlist -->

## How the protection works {#funktion}

Every area of the PBX reports failed attempts:

| Area | What counts as a failed attempt |
|---|---|
| **SIP / phones** | wrong SIP password, registering for someone else's number, broken credentials, a call with another extension's caller number |
| **Web interface** | wrong password when signing in or when changing your own password, wrong secret part in the provisioning address |
| **API** | invalid API key |
| **Voicemail PIN** | wrong PIN when listening to voicemail on the phone |

If too many failed attempts come from one IP address within the time window, it is banned, **for all areas**. A banned address gets no answer anymore, neither from the phone part nor from the web interface.

Every further ban of the same address lasts twice as long as the one before, up to the maximum. Whoever keeps trying is quickly locked out for days.

> [!NOTE]
> The PBX's own computer (127.0.0.1 or ::1) is never banned. If you have locked yourself out, sign in directly on the PBX's PC at `http://localhost:8080` and lift the ban.

## The rules {#regeln}
<!-- keywords: attempts, time window, ban duration, threshold -->

The **Rules** table shows per area when a ban happens. The defaults are:

| Area | Attempts | Time window | First ban | At most |
|---|---|---|---|---|
| SIP / phones | 5 | 10 minutes | 15 minutes | 7 days |
| Web interface | 5 | 10 minutes | 15 minutes | 7 days |
| API | 10 | 10 minutes | 15 minutes | 7 days |
| Voicemail PIN | 3 | 10 minutes | 30 minutes | 7 days |

Example: a phone with a mistyped password tries to register five times and is banned for 15 minutes. If it happens again, it is 30 minutes, then 60 and so on.

## Banned addresses {#sperren}
<!-- keywords: unban, release, lift, permanent -->

The list shows every banned address with area, reason (for example "wrong password for admin"), number of attempts, which ban it is, and when the ban ends.

- **Unban** lifts the ban at once. Use it when one of your own phones or a colleague was banned by mistake, after the password has been corrected.
- **Ban permanently** turns a temporary ban into an unlimited one. Useful for addresses that are clearly attackers.
- **Show expired too** shows earlier bans that have already ended. This way you see who has tried several times.

Bans appear live without reloading the page. The number of currently banned addresses is also shown on the [overview](dashboard#kennzahlen).

## Ban an address by hand {#manuell}

**Ban IP** opens a window for an IP address and a reason. The ban is permanent until you lift it with **Unban**. The area then shows "manual".

## Allow list {#ausnahmen}
<!-- keywords: allowlist, whitelist, office LAN, never ban, trusted, CIDR -->

Networks on the allow list are never banned. Enter the office network there, for example, so that one phone with a wrong password doesn't lock out the whole floor when everyone goes online through the same router.

1. Under **Network or IP**, enter a single address (`192.168.1.20`) or a whole network in CIDR notation (`192.168.1.0/24`).
2. Optionally a **Note**, for example "Office LAN".
3. **Add.**

> [!WARNING]
> Don't enter large public networks. Whatever is on the allow list can try passwords as often as it likes.

## Block list for callers {#sperrliste}
<!-- keywords: block list, blacklist, block, nuisance calls, spam, robocalls, unwanted callers -->

The **Block list** card keeps outside callers away. An entry consists of:

- **Number:** a phone number like `030 1234567` or `+49 30 1234567` (the PBX compares both forms) or a beginning followed by `*`, for example `+49900*` for all 0900 numbers.
- **What happens:** **Reject** (nothing rings, the caller hears "declined"), **Message, then hang up** ("This line does not accept your call") or **Send to** a target, for example a mailbox.
- **Blocked until** (optional): after this the entry no longer applies.
- **Note.**

The **Turned away** column counts how often an entry was hit. **Import** adds many numbers at once, one per line, optionally with a note after `;`, or as a CSV file. It's quicker from the call list: on the [Extensions](extensions#details) page every inbound call has a ⊘ button. On the phone, `*30` blocks the last outside caller (see [On the phone](phone-usage#sperren)).

Contacts marked as VIP in the [phonebook](phonebook) always get through.

## Anonymous callers {#anonym}
<!-- keywords: anonymous, withheld number, no caller ID, unknown, private, CLIR -->

The **Callers without a number** card sets what happens to anonymous calls: **Put through as usual** (default), **Reject**, **Message: please call with your number** or send to a target. With **Only while this schedule is closed** the rule applies, for example, only outside business hours (see [Time control](timectl)).

## More tips {#tipps}
<!-- keywords: secure, password, port, router, toll fraud -->

- Let the PBX generate the SIP passwords. They are long and random. See [Extensions](extensions#passwort).
- Give extensions only the [dialing permissions](extensions#berechtigungen) they need. International and premium numbers are the expensive targets in toll fraud.
- Only forward the ports in the router that you really need. For phones on your own network nothing needs to be forwarded at all. See [Installation](installation#firewall).
- For phones outside the office, SIP over TLS (port 5061) is better than unencrypted SIP. See [Certificate](settings#certificate).
- Access for [AI agents](agents#levels) is off by default and only works in the local network. Give an agent only the level it needs.
- Every change to the PBX is recorded in the audit log with user and time; the [overview](dashboard#aenderungen) shows the latest entries.
