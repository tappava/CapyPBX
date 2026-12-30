# Call chains

A call chain moves a call on step by step until somebody picks up. A typical example for the main number: first reception for 15 seconds, then sales as well, and if still nobody answers, voicemail.

<!-- keywords: chain, escalation, call flow, steps, ring chain, call distribution, follow me -->

![Edit call chain](img/en-chain-dialog.webp "Every row is a step. Below, the preview explains in words what happens.")

## Create a chain {#anlegen}

1. Open **Groups & chains** and click **New call chain**.
2. Enter a **Name**, for example "Reception".
3. Optionally a **Number**, so the chain can also be called internally. Inbound routes, voice menus and time rules can use the chain as a target even without a number.
4. Add steps with **Add step** and sort them by dragging the ⋮⋮ handle or with the arrows. The × removes a step.
5. Check the **preview** and **save**.

## The fields of a step {#stufe}

| Field | Meaning |
|---|---|
| **Type** | User (extension), Group, External number, Queue, Voice menu or Voicemail. |
| **Target** | The extension, group etc. For "External number" the number with the outside line prefix, for example `00171 2345678`. |
| **Seconds** | How long this step rings before the next one joins (at least 5). |
| **previous keep ringing** | If ticked, the phones of the previous steps don't stop ringing but keep ringing together with the new step. |

## When does the next step start? {#weiter}

The chain moves to the next step when

- the target is **busy** (on a call, "Do not disturb", rejects),
- the target is **offline** (no phone registered),
- **nobody is available** in a group, or
- **nobody picks up** before the step's seconds run out.

After the last step the call ends when its time runs out.

## Steps where the PBX answers {#lokal}

Queue, voice menu and voicemail are targets where the PBX itself answers. They end the chain: from then on the caller is in the queue, in the menu or speaking to the mailbox. So they belong at the **end** of a chain.

## The preview {#vorschau}

Below the steps the PBX describes in plain sentences how a call runs through the chain, for example:

1. Rings 101 Anna Becker. Next when busy, offline, nobody free or no answer after 15 seconds.
2. Group Sales, all at once. The previous steps keep ringing. Next when … after 20 seconds.
3. Goes to Voicemail Support mailbox (the PBX answers).

The same description is shown in the list on the page.

> [!RUFUS]
> If the same person is in several steps, their phone still rings only once. There are no duplicate calls.

## Typical chains {#beispiele}
<!-- keywords: example, template, recommendation -->

- **Reception:** Reception (15 s) → group Sales with "previous keep ringing" (20 s) → voicemail.
- **Boss with mobile:** extension 101 (20 s) → external number mobile (25 s) → mailbox of 101.
- **On-call service:** group Technicians (30 s) → external number on-call mobile (60 s).

How calls from outside get into the chain is described under [Routing](routing#eingehend). In the evening and on public holidays a [time rule](timectl) can bypass the chain.
