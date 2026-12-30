# On the phone: codes and how-to

This chapter is for everyone who works with the phones. It lists all of the PBX's feature codes and explains the most important functions on the phone. Meant for printing and handing out.

<!-- keywords: feature codes, star codes, codes, how to use, cheat sheet, quick guide, staff -->

## All codes at a glance {#codes}

| Code | Function |
|---|---|
| `101` | call an internal extension, group, chain, queue, voice menu or mailbox directly |
| `0` + number | call outside (outside line prefix, depending on the [outbound route](routing#ausgehend)) |
| `110`, `112` | emergency call, always works, even without `0` |
| `*8` | pick up a call ringing in your group |
| `**101` | pick up the call ringing at 101 |
| `*97` | listen to your own voicemail |
| `*97` + number | listen to another mailbox, for example `*97800` (PIN required) |
| `*98` | record a prompt on the phone |
| `*45` | log in to all your queues |
| `*46` | log out of all your queues |
| `*47` | pause in the queues on/off |
| `*0` + speed dial | call a contact from the phonebook, for example `*012` |
| `*21` + target | forward all calls, for example `*2100171234567`; `*21` alone turns it off |
| `*61` + target | forward when you do not answer; `*61` alone turns it off |
| `*67` + target | forward when busy; `*67` alone turns it off |
| `*76` | do not disturb on/off |
| `*31` + number | make this one outside call without your number |
| `*32` | withhold your number permanently on/off |
| `*30` | block the last outside caller |
| `70` | park a call (transfer it there) |
| `71` to `79` | take a parked call |
| `850` … | join a [conference room](conferences) (the administrator sets the numbers) |
| `*1` during a call | start, pause and resume a recording (if allowed) |

The administrator can change or switch off the star codes under [Settings → Codes](settings#codes). That is also where you see which codes apply to you.

## Making and answering calls {#anrufen}

- **Internal:** just dial the number, for example `102`.
- **External:** `0` before the number, for example `0 030 1234567` or `0 0171 2345678`. Local calls work without the area code if the trunk has the area code set.
- **From the phonebook:** Directory key → *CapyPBX*. The PBX adds the outside line prefix itself.
- With a headset or the speaker key you answer calls hands-free.

## Hold and toggle {#halten}
<!-- keywords: hold, music, toggle, swap, two calls -->

During a call press **Hold**. The other party hears the [music on hold](audio#halten). **Resume** reconnects you. With two calls you switch back and forth with the line key.

## Transfer {#vermitteln}
<!-- keywords: transfer, forward a call, hand over, blind, attended, consult -->

**Blind transfer** (without announcing):

1. During the call press **Transfer**.
2. Dial the target number.
3. Press **Transfer** again right away (or hang up, depending on the model).

The target rings, the caller hears hold music. If nobody answers, the call rings back at your phone.

**Attended transfer** (with announcing):

1. During the call press **Transfer**.
2. Dial the target number and wait until your colleague picks up. The caller hears hold music.
3. Announce the call briefly ("I have Mrs Miller for you"), then press **Transfer**. Caller and colleague are connected.

It's even faster with a [status key](linekeys): press your colleague's key during the call.

## Pickup {#heranholen}

When a colleague's phone rings and you want to answer:

- `*8` picks up a call from your own group,
- `**` and your colleague's number, for example `**102`, picks up exactly their call,
- or press their flashing [status key](linekeys).

## Do not disturb {#nicht-stoeren}
<!-- keywords: DND, do not disturb, quiet, mute -->

`*76`, the phone's DND key or the [Extensions](extensions#details) page switches "Do not disturb" on; `*76` again switches it off. A prompt confirms the new state. Calls are then treated as busy: your "When busy" forwarding or your voicemail takes over. Groups and queues skip you.

## Voicemail {#anrufbeantworter}

When the message lamp is lit, press the message key (or dial `*97`). Menu: [[1]] listen, [[2]] record greeting. While listening: [[1]] repeat, [[7]] delete, [[9]] next. More under [Voicemail](voicemail#abhoeren).

## Queues (for agents) {#agenten}

- `*45` when you start work: you get calls from all queues where you are an agent.
- `*47` for a short break, `*47` again ends it.
- `*46` when you finish for the day.

A prompt confirms each one.

## Record a prompt {#ansage}

`*98`, then the prompt's number (shown after the `#` in [Prompts & music](audio#aufnehmen)) and [[#]]. Speak after the tone, finish with [[#]], then [[1]] listen, [[2]] save, [[3]] record again.

## Set up forwarding {#weiterleitung}
<!-- keywords: call forwarding, divert, *21, *61, *67, mobile -->

You switch forwarding on the phone yourself:

- `*21` and the target forwards **all** calls, for example `*21102` to a colleague or `*2100171234567` to a mobile (with the outside line prefix `0`).
- `*61` and the target forwards when you **do not answer**.
- `*67` and the target forwards when you are **busy**.
- The code alone (or the same target again) switches the forwarding off.

A prompt confirms each change. The PBX rejects an invalid target with a prompt. The administrator sees and changes the same forwarding on the [Extensions](extensions#weiterleiten) page, which also has "when offline".

## Withhold your number {#unterdruecken}
<!-- keywords: CLIR, anonymous, hide number, withhold, private, *31, *32 -->

- `*31` before the number, for example `*3100301234567`, makes just this one call without your number.
- `*32` withholds your number permanently; `*32` again shows it again.

This applies to outside calls. Colleagues still see your number internally.

## Block a caller {#sperren}
<!-- keywords: block, blacklist, nuisance call, spam, *30, block list -->

Right after an annoying call, dial `*30`: the number of the last outside caller goes on the [block list](security#sperrliste) and is turned away from then on. A prompt confirms the number. An administrator can unblock it on the [Security](security#sperrliste) page.

## Park a call {#parken}
<!-- keywords: park, parking slot, call park, take over, 70, 71 -->

You want to continue a call on another phone or hand it to a colleague, but you don't know where they are:

1. Transfer the call to `70` (like a [blind transfer](#vermitteln)).
2. The prompt names the slot, for example `71`. The caller hears hold music.
3. Dial `71` on any phone and the call is there.

If nobody takes the call, it rings back at your phone after two minutes. A [park key](linekeys#typen) shows which slot is taken and takes the call with one press. The administrator sets the numbers and the time on the [Groups](groups#parken) page.

## Conference {#konferenz}
<!-- keywords: conference, conference call, conference room, meeting, several people, *6 -->

Dial the number of a [conference room](conferences), for example `850`, and after the prompt key in the PIN followed by [[#]] if the room has one. In the room:

- [[*]] [[6]] mutes and unmutes you,
- [[#]] tells you how many participants are in the room.

A short tone signals when someone joins or leaves.

## Record a call {#aufzeichnen}
<!-- keywords: record, recording, tape, *1 -->

If the administrator allows [recording on demand](recording#auf-wunsch), key in `*1` during a call: both sides hear "This call is being recorded". `*1` again pauses the recording (a tone), another `*1` resumes it.
