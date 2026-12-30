# Routing: outbound and inbound

Routes decide which trunk is used for a call to the outside (outbound) and where a call from outside rings (inbound). Both are on the **Trunks & routing** page below the trunks.

<!-- keywords: route, dial rule, numbering plan, dial plan, outside line, prefix, incoming calls, called number -->

## Outbound routes {#ausgehend}
<!-- keywords: outside line, dial 0, prefix, least cost routing, fallback trunk, failover -->

An outbound route says: "If a dialled number starts with this **prefix**, use this **trunk**." The usual outside line prefix is `0`.

![Edit outbound route](img/en-outbound-dialog.webp "Prefix 0 to the trunk, the 0 is removed before dialling out.")

| Field | Meaning |
|---|---|
| **Name** | For example "Outside line". |
| **Prefix** | What is dialled before the number, for example `0`. You can also use longer prefixes such as `0049` or `9`. |
| **Trunk** | The trunk for this route. |
| **Fallback trunk** | Used when the first trunk is not available (failed, disabled or all lines busy). |
| **Remove prefix before dialling out** | Usually on: `0 030 1234567` becomes `030 1234567`, converted to the provider's format. |
| **Active** | Off: the route is ignored. |

How the route is chosen:

- If several routes match, the **longest prefix** wins. So `00` (international) can go over a different trunk than `0`.
- The extension's [dialing permissions](extensions#berechtigungen) are checked. If it may not call the number, the call is rejected.
- The number shown is the extension's **Outgoing caller ID** or, if it has none, the trunk's.
- **Emergency numbers 110 and 112** always work, even without the outside line prefix and without permission, via the first active route.

> [!TIP]
> From the phones' phonebook you dial without the outside line prefix: the PBX adds it to external numbers there automatically (see [Phones](phones#einstellungen)). Calling back from the call list works if the trunk has a "Prefix for call back".

## Inbound routes {#eingehend}
<!-- keywords: call from outside, main number, DID, assign number, where does it ring -->

An inbound route says: "A call to this **number** goes to this **target**."

![Edit inbound route](img/en-inbound-dialog.webp "All other calls (*) go to the main menu, outside office hours to voicemail.")

| Field | Meaning |
|---|---|
| **Name** | For example "Reception". |
| **Number** | Which called number matches: the **full number** (`+49 30 1234567`, `030 1234567`), with a DID block just the **extension suffix** (`50`), or `*` for **all others**. |
| **Only for trunk** | Does the route only apply to calls over a certain trunk? Default: all trunks. |
| **Target** | Extension, group, call chain, queue, voice menu or voicemail. |
| **Schedule** and **Outside hours** | Optional: when the [schedule](timectl#zeitplaene) is closed, the call goes to the second target, for example voicemail. |
| **Active** | Off: the route is ignored. |

### Which route wins? {#reihenfolge}

1. A route with exactly this **full number**.
2. A route with the matching **extension suffix** of the trunk's base number.
3. The route `*` (all others).

If several are equally good, the one limited to the trunk the call came in on wins. After that, the route's [time rules](timectl#regeln) apply, and before everything the [VIP routing](phonebook#vip) from the phonebook.

### DID suffixes without their own route {#durchwahl}
<!-- keywords: DID, direct dial-in, extension suffix, base number, -25 -->

If the trunk has a **base number** and no route matches, the internal number with the same suffix rings automatically: a call to `+49 30 123456-25` reaches extension 25, `-600` the group 600. If the number doesn't exist internally, the call is rejected.

> [!WARNING]
> A route with `*` matches everything and therefore takes precedence over this automatic DID routing. If you want both on a DID block, create a route with the full base number (for example `+49 30 123456`) for reception instead of `*`, and if needed one with the suffix `0`.

### When no route matches {#keine-route}

If no route matches and there is no DID suffix, the PBX rejects the call. The provider then usually plays the caller an announcement such as "This number is not in service". So always create a `*` route or one for the main number.

## Examples {#beispiele}

**Single line with several numbers (multi-number line):**

| Number | Target |
|---|---|
| `030 1234567` | voice menu "Main menu" |
| `030 1234568` | group "Accounting" |
| `*` | group "Reception" |

**DID block `+49 30 123456`:**

| Number | Target |
|---|---|
| `+49 30 123456` | call chain "Reception" (call to the base number without suffix) |
| `0` | call chain "Reception" (suffix -0) |
| `50` | queue "Support" |
| (no route) | `-101`, `-102` … ring the extensions automatically |
