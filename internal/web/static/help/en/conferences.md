# Conference rooms

In a conference room any number of callers talk with each other. Every room has its own internal number, for example `850`. Whoever dials it is in the room: colleagues at their desk phones as well as outside callers who get there through an [inbound route](routing#eingehend) or a [voice menu](ivr).

<!-- keywords: conference, conference call, meeting, bridge, room, PIN, moderator, host, mute -->

## Create a room {#anlegen}

**New conference room** opens the dialog:

| Field | Meaning |
|---|---|
| **Name** | For example "Team meeting". |
| **Number** | Internal number, for example `850`. It must not belong to an extension, group or other function. |
| **Participant PIN** | Only callers who know the PIN get in. Empty = anyone who dials the number. |
| **Host PIN** | Whoever enters this PIN is a host (moderator). Empty = the room has no host. |
| **Maximum participants** | When the room is full, the next caller hears "The conference room is full". |
| **Announce the number of participants on joining** | On joining, the PBX says how many participants are already there. |
| **Participants hear music until the host joins** | The conference only starts when someone joins with the host PIN. Until then the participants hear hold music. |
| **The conference ends when the host hangs up** | When the last host hangs up, everyone else hears "The conference has ended" and is disconnected. |

The last two options require a host PIN.

## Join {#teilnehmen}

1. Dial the room's number.
2. If the room has a PIN: after the prompt, key in the PIN followed by [[#]]. After three tries the PBX hangs up.
3. The first participant hears "You are the first participant in the conference". Everyone else hears the number of participants if that option is on.

A short high tone signals that someone joins, a lower one that someone leaves.

### Keys in the room {#tasten}

| Key | Function |
|---|---|
| [[*]] [[6]] | mute and unmute yourself |
| [[#]] | announce the number of participants |

## Running conferences {#live}

The **Conferences** page shows every room with all participants, whether they are hosts, how long they have been in and whether they are muted. The list updates by itself.

- **Mute / Unmute:** The participant still hears everything, the others no longer hear them. Handy with background noise.
- **Remove:** This participant's call ends.

Users with the administrator or operator role may do both. Only administrators may create, change and delete rooms.

## Tips {#tipps}

- Outside participants reach the room through an inbound number: point an [inbound route](routing#eingehend) to a [voice menu](ivr) and give one key the action "External number" with the room number as its target.
- A [status key](linekeys#typen) with the room number is lit while anyone is in the room.
- The PBX mixes the voices in HD quality (16 kHz). Participants with G.711 sound as usual, with G.722 in HD.
