# Line keys & busy lamps (BLF)

Yealink phones have function keys with lamps next to the display. The PBX assigns them for you: with the phone's own line, with **status keys** (BLF, busy lamp field) for colleagues, with **speed dials** and functions such as voicemail or do not disturb. Keys that many people share you set up once in a [template](phones#vorlagen). The phones load the assignment automatically.

<!-- keywords: BLF, busy lamp field, lamp key, function key, DSS key, line key, speed dial, see colleagues, key layout, voicemail key, do not disturb key -->

## Assign keys {#belegen}

1. Open **Extensions** and click the person.
2. Click **Line keys** on the right. The dialog shows the keys the way they sit on the phone: left and right of the display, ten keys per page.
3. Click a key and choose its **Type**, **Target** and **Label** below.
4. **Save.** The phones reload their keys at once.

![Line keys of an extension](img/en-ext-linekeys.webp "Dashed keys come from the template; the person assigned keys 2 and 10 themselves.")

| Field | Meaning |
|---|---|
| **Type** | What the key does, see [key types](#typen). |
| **Target** | For BLF the colleague's extension, for speed dial and call forwarding the number. Spaces and dashes are fine. |
| **Label** | Text on the display next to the key. Empty = name or number. |

- **Dragging** a key onto another swaps the two.
- With more than ten keys, switch pages with **Page 1, 2, 3** at the top.
- Keys the model doesn't have are shown faded. The phone ignores them.

## Keys from the template {#vorlage}
<!-- keywords: extension template, key template, new phone, replace phone, inherit keys -->

At the top of the dialog you choose the **Template of this extension**. Its keys appear **dashed** and marked "from template". This way you don't set up the same keys for every person. How to create a template with keys is described under [Templates](phones#vorlagen).

- If you assign a dashed key yourself, your assignment **overrides** the template, for that key only.
- **Empty (hide the template key)** frees a key of the template for this person.
- Choosing **As in template** removes the own assignment of a key again. **Remove own assignment** does this for all keys.

> [!TIP]
> The template belongs to the person, not to the device. When someone gets a new phone and you assign it to their extension, the phone loads the same keys and settings.

## The key types {#typen}

- **Own line:** Usually key 1. Shows your own extension and lets you hold several calls.
- **Status key (BLF):** Shows a colleague's state:
  - off: available
  - flashing: their phone is ringing
  - lit: they are on a call
  - Pressing it when they are free **calls them**. Pressing it while their phone rings **picks up the call**. Pressing it during your own call **transfers** the call to them.
- **Parking slot:** Lit while a call waits on this [parking slot](groups#parken). One press takes the call; one press during your own call parks it there.
- **Conference room:** A status key (BLF) with the number of a [conference room](conferences) is lit while anyone is in the room. One press joins the room.
- **Speed dial:** Dials a fixed number, for example the boss's mobile or a supplier. Enter external numbers with the outside line prefix, for example `00171 2345678`.
- **Voicemail:** Calls your own [voicemail](voicemail) (`*97`).
- **Do not disturb:** Turns do not disturb on and off (through the `*76` code, so the PBX knows about it too).
- **Group pickup:** Picks up a call that is ringing in your own group (`*8`).
- **Transfer, Hold, Conference:** The functions of the current call on a key of their own.
- **Call forwarding:** Turns forwarding to the entered number on and off (through the `*21` code).
- **Phonebook, Call history:** Open the PBX [phonebook](phonebook) or the phone's call list.

## Suggest from groups {#vorschlag}

**Suggest from groups** assigns the person's keys to all colleagues who are in a [group](groups) with this person. The suggestion only takes effect when you **Save**, so you can adjust it first.

> [!TIP]
> How many keys a phone has depends on the model. A T46U has 10 keys next to the display, continued on further pages. Keys beyond what the phone has are shown on further pages or not at all.

## Technical background {#technik}

The lamps work through SIP subscriptions (dialog state per RFC 4235). The phone subscribes to its colleagues' state at the PBX, and the PBX reports every change immediately. The message waiting lamp for new voicemail (MWI) works the same way. See [Glossary](glossary).
