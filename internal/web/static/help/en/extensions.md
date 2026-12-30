# Extensions

An extension is an internal phone number, for example 101. Usually it belongs to a person or a phone. On the **Extensions** page you create them and see live who is available, who is on a call and whose phone is ringing.

![The Extensions page](img/en-extensions.webp "List with live status, on the right the details of the selected extension.")

<!-- keywords: extension, internal number, subscriber, user, station, DID -->

## The list {#liste}

- **Status filter:** The buttons above the list filter by status and show how many extensions are in each state: All, Available, On a call, Ringing, Do not disturb, Offline.
- **Search:** Finds extensions by name or number.
- **Columns:** Name and number, status, activity (who they are talking to, with direction → outgoing, ← incoming and running duration), device (model and IP address of the registered phone).
- When an extension rings, its row is highlighted.
- Clicking a row shows the **details** on the right. **Edit** opens the dialog.

### What the statuses mean {#status}
<!-- keywords: available, busy, offline, ringing, do not disturb, green, red, grey -->

| Status | Meaning |
|---|---|
| **Available** (green) | A phone is registered and not on a call. |
| **On a call** (red) | The extension is on the phone. |
| **Ringing** (yellow) | A call is ringing on this phone right now. |
| **Do not disturb** (purple) | "Do not disturb" is on. Calls are treated as busy. |
| **Offline** (grey) | No phone is registered, or the extension is disabled. |

## Details and actions {#details}
<!-- keywords: hang up, end call, do not disturb, DND, recent calls, call log -->

To the right of the list you see for the selected extension: status, email, codecs, device with firmware, the address the phone registered from (with transport UDP/TCP/TLS and the hint **NAT** if the phone is behind a router), how long the registration is valid, and the last five calls with their result. **Show all** opens all [calls](calls) of this number.

Below are the actions:

- **Do not disturb on/off:** Switches "Do not disturb" (DND) for this extension. Calls to it are then treated as busy. The "When busy" forwarding or the mailbox takes over. Groups skip it.
- **SIP credentials:** Shows server, username, password and realm for setting up a phone by hand, with a copy button.
- **Line keys:** Assigns the phone's function keys, see [Line keys](linekeys).
- **Hang up:** Appears during a call and ends it at once.

![SIP credentials](img/en-ext-credentials.webp "Enter these in the phone under Account if it does not set itself up.")

## Create and edit an extension {#dialog}

**New extension** or **Edit** opens this dialog:

![The extension dialog](img/en-ext-dialog.webp "All settings of an extension in one dialog.")

### Number and name {#nummer}

- **Number:** 2 to 6 digits, not starting with 0 (0 is reserved for the outside line). Every number may exist only once, including as a group, chain, queue, voice menu or mailbox.
- **Name:** Shown on the display of the person called and in all lists.
- **Email:** For sending voicemail messages, see [Voicemail](voicemail).
- **Language:** Language of the prompts for this extension (for example when listening to the mailbox) and of the phone menu if the phone is set up by the PBX.

### Codecs {#codecs}
<!-- keywords: codec, G.722, HD, G.711, Opus, a-law, u-law, voice quality, audio -->

Codecs decide how speech is transmitted. A tick turns a codec on, the arrows change the order (order = preference, the preferred one is at the top).

| Codec | Property |
|---|---|
| **G.722 (HD)** | Wideband, sounds much clearer. Default on Yealink. Recommended for internal calls. |
| **G.711 a-law** | Classic telephone quality. Standard with phone providers in Europe. |
| **G.711 µ-law** | Like a-law, but common in North America and Japan. |
| **Opus** | Modern, very efficient codec, good on poor connections. |

At least one codec must be active. The PBX negotiates the best common codec with both sides.

### Outgoing caller ID {#rufnummer}
<!-- keywords: caller ID, CLIP, CLI, displayed number, presented number -->

The number people outside see. Empty means: the trunk's number. With a DID block you enter the full number, for example `030 123456-25`. Whether the provider accepts a number is up to the provider.

### Withhold the number {#unterdruecken}
<!-- keywords: CLIR, anonymous, hide number, withhold -->

**Withhold the number on outside calls** sends this extension's outside calls without a number. On the phone, `*32` toggles this, and `*31` before a number applies to that call only (see [On the phone](phone-usage#unterdruecken)).

### Call recording {#aufzeichnung}

**As in the settings**, **Always record** or **Never record**. More under [Call recording](recording#nebenstelle).

### Forward {#weiterleiten}
<!-- keywords: call forwarding, divert, redirect, mobile, when busy, no answer, offline -->

Four kinds of forwarding, each independent of the others. Enter the number the way you would dial it on the phone: internal (for example `102` or the number of a group, chain or mailbox) or external with the outside line prefix (for example `00171 2345678`). Empty means off.

| Field | When |
|---|---|
| **Always** | Every call goes on immediately, the phone does not ring. |
| **When busy** | The extension is already on a call, has "Do not disturb" on or rejects the call. |
| **No answer after** | After the set time (5 to 300 seconds, default 20) without answer. |
| **When offline** | No phone is registered, for example because it is switched off. |

> [!NOTE]
> Forwarding applies to calls made directly to the extension. If it rings as a member of a group, chain or queue, the group decides what happens next. Forwarding to its own number is not allowed, and the PBX stops loops after five hops.

### The extension's mailbox {#mailbox}

If the extension has its own mailbox (created under [Voicemail](voicemail)), it answers when no forwarding applies: after the "No answer after" time, at once when busy or offline.

### May call {#berechtigungen}
<!-- keywords: dialing permissions, call barring, international calls, premium numbers, 0900, block mobile, class of service -->

Decides where the extension may call outside:

| Permission | Examples |
|---|---|
| **Internal** | other extensions, groups, mailboxes |
| **Landline** | local and long-distance calls within the country |
| **Mobile** | mobile numbers (in Germany 015x, 016x, 017x) |
| **International** | everything with 00 or + and another country code |
| **Premium numbers** | 0900, 0137, 0138, 0180, 0190, 012 and directory services 118xx, often expensive |

New extensions may call Internal, Landline and Mobile. The emergency numbers **110 and 112 are always allowed**, even without permission and without the outside line prefix.

### Active {#aktiv}

If **Active (phone may register)** is off, no phone can register with this extension, and calls to it are treated as offline. Handy for staff on long leave or people who have left, without deleting everything.

### SIP password {#passwort}
<!-- keywords: SIP password, phone password, show password, copy, new password -->

When you create an extension, the PBX generates a long random password. When editing, **Show** reveals it and **Copy** puts it on the clipboard. **Generate new SIP password** assigns a new one on save. Phones set up by the PBX fetch it automatically. Phones set up by hand must be updated.

> [!TIP]
> Anyone who knows an extension's password can make calls with it, including outside calls at your expense. Only hand it out when needed, and generate a new one when a phone is lost.

## Delete an extension {#loeschen}

**Delete** in the dialog removes the extension after asking. Registered phones lose their connection. If the extension is still used somewhere (for example as the target of an inbound route), the PBX tells you where.

## Set up a phone by hand {#von-hand}
<!-- keywords: softphone, manual, Zoiper, MicroSIP, Linphone, other phone, Fritzbox -->

Phones that don't set themselves up (other vendors, softphones on a PC or mobile) are configured with the **SIP credentials**:

- **Server / registrar / proxy:** the address of the PC running the PBX, port 5060
- **User, register name, auth name:** the extension number
- **Password:** the SIP password
- **Transport:** UDP or TCP (port 5060), TLS (port 5061)

Several phones may register with the same extension. Then they all ring at once, and whoever picks up first gets the call.
