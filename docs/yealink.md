# Yealink phones

CapyPBX sets Yealink phones (T3x, T4x, T5x and similar) up on its own. You assign a
phone to an extension; account, codecs, line keys, phonebook, language and time follow.

Yealink is a trademark of its owner. CapyPBX is an independent project, not affiliated with or
endorsed by Yealink.

## 1. Let the phone find the PBX

Pick one of these:

- **Plug and play** (same network): a factory-new phone asks the network for a PBX and gets the
  answer automatically. Nothing to do.
- **DHCP option 66** in the router: set it to the provisioning address shown on the **Phones**
  page (`http://<pbx>:8080/prov/<token>/`). Works for every phone in the network.
- **By hand** on the phone's web page: *Settings → Auto Provision → Server URL* = that address,
  then "Autoprovision now".

After a factory reset (hold OK for 10 seconds, or menu → Advanced → Reset) the phone appears on
the **Phones** page as "Not assigned".

## 2. Assign it

**Phones → Edit** → pick the extension → Save. Within two minutes the phone loads its settings and
registers. Phones can be added in advance by MAC address (sticker under the phone).

- ⟳ *Reload configuration* sends the phone a check-sync; ⏻ restarts it.
- The phone's own web interface uses user `admin` and the password shown on the Phones page.

## 3. Line keys and status lamps

**Extensions → select a user → Line keys.** Key 1 is the user's own line. A *status key (BLF)*
lights up when a colleague is on the phone; pressing it calls them, picks up their ringing call
or transfers the current call. "Suggest from groups" fills in the colleagues of the user's groups.

## 4. Your own settings

**Phones → Configuration** edits Yealink settings (`key = value`, one per line) with a live
preview of the file the phone downloads. Layers, later ones win:
*all models → model → named template → single phone*. Templates (e.g. "Reception") can be copied
and assigned to many phones.

Examples:

```
lang.gui = German
phone_setting.backlight_time = 60
features.dnd.enable = 1
```

## 5. Phonebook and firmware

- **Phonebook**: contacts appear on the phones under *Directory → CapyPBX* and as caller
  names. Import CSV (e.g. from Outlook) or vCard.
- **Firmware**: upload the `.rom` file per model on the Phones page; phones of that model update
  on their next download.

## Feature codes

| Code | Function |
|---|---|
| `*8` | pick up a call ringing in your group |
| `**101` | pick up the call ringing at 101 |
| `*97` | listen to voicemail |
| `*98` + number | record a prompt |
| `*45` / `*46` / `*47` | queue log in / log out / pause |
| `*0` + code | speed dial from the phonebook |
| `*21` / `*61` / `*67` + target | forward always / on no answer / when busy (code alone = off) |
| `*76` | do not disturb on/off |
| `*31` + number, `*32` | withhold your number once, or permanently on/off |
| `*30` | block the last outside caller |
| `70`, `71`–`79` | park a call, take it from a slot |
| `*1` during a call | start / pause / resume a recording (needs RFC 2833 DTMF, the default) |

All star codes are defaults and can be changed under **Settings → Codes**. Provisioned phones get
their DND, forwarding, pickup and voicemail keys rewritten to the current codes. A **park** key
lights up while a call waits on its slot; a BLF key on a conference room number lights up while
the room is in use.

## Problems

- Phone not on the list: check that it reaches `http://<pbx>:8080` (same network, firewall). On
  the phone: *Status* shows the provisioning result.
- Registered but no audio: UDP 10000–10999 must be open; see the Logs page with `sip` on *debug*.
