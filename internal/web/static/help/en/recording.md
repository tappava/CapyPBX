# Call recording

The PBX can record calls: automatically by fixed rules or on demand with a code on the phone. Every recording is a stereo WAV file: the caller on the left, the called party on the right. Only administrators may listen to recordings.

<!-- keywords: recording, record, call recording, tape, WAV, retention, privacy, GDPR, compliance -->

> **Legal note:** Calls may usually only be recorded if everyone involved agrees. Leave the "This call is being recorded" announcement on and follow the laws of your country.

## Settings {#einstellungen}

Under **Settings → Recording**:

| Setting | Meaning |
|---|---|
| **Record automatically** | **No**, **Calls with outside parties** or **All calls**. |
| **Record on demand** | Extensions may start, pause and resume during a call with a code (see below). |
| **Announce to both parties** | At the start both hear "This call is being recorded". On by default. |
| **Keep for (days)** | The PBX deletes older recordings automatically, 30 days by default. 0 = keep. |

### Per extension {#nebenstelle}

The dialog of an [extension](extensions#aufzeichnung) has a **Call recording** choice:

- **As in the settings:** the setting above applies.
- **Always record:** every call of this extension is recorded, internal ones too.
- **Never record:** calls of this extension are never recorded, for example for the works council or HR. "Never" always wins.

## Record on demand {#auf-wunsch}

If it is allowed, you key in `*1` during a call:

1. First `*1`: recording starts, both sides hear the announcement.
2. Next `*1`: pause, both hear a short tone. The pause is silence in the file.
3. Next `*1`: recording continues.

You can change the code under [Settings → Codes](settings#codes). It only works with phones that send key tones as RFC 2833/4733 events (the default of almost all phones).

## Listen to recordings {#anhoeren}

- At the bottom of the **Recording** tab you find all recorded calls. **Listen to recording** opens a player with **Download** and **Delete**.
- On the [Calls](calls) page the **Recorded** filter shows all calls with a recording.
- On the [Extensions](extensions#details) page, calls with a recording have a ▶ button in the extension's call list.
- On the [Dashboard](dashboard), running calls that are being recorded carry the **● REC** sign.

Every play and delete is written to the audit log (see [Recent changes](dashboard#aenderungen)).

## Where the files are {#dateien}

In the data folder under `recordings/year/month/`, one WAV file per call (16 kHz, 16 bit, stereo, about 4 MB per minute). [Backups](backups) do not include the recordings. Back up the folder yourself if needed.

The PBX does not record calls using the Opus codec. For extensions that should be recorded, put G.722 or G.711 first (see [Codecs](extensions#codecs)).
