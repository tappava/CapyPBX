# Prompts & music

On this page you manage everything callers hear: your own prompts (for voice menus, queues, mailboxes), the built-in system prompts and the hold music.

![Prompts & music](img/en-audio.webp "Your own prompts per language, hold music, and on the right the music on hold.")

<!-- keywords: prompt, announcement, audio, sound, greeting, MP3, WAV, recording, text to speech, TTS, music -->

## Your own prompts {#ansagen}

A prompt has a name and one file per language (German and English). If a language is missing, the other one plays. In the list you see each prompt's number (`#3`), what it is used for, and per language a player, the source (uploaded, recorded on the phone, from text) and the length.

1. **New prompt**, enter a name, for example "Main menu greeting", and optionally a usage ("voice menu 500"). The usage is just a note for you.
2. Add a file for each language in one of these three ways:

### Upload a file {#hochladen}
<!-- keywords: upload, MP3, WAV, file, studio -->

**Upload** takes a WAV or MP3 file. The PBX converts it to the phone format automatically (16 kHz, mono). Voice-overs from a studio or your own recordings on the PC work best this way.

### Record on the phone (*98) {#aufnehmen}
<!-- keywords: *98, record, phone, speak yourself -->

1. Dial `*98` on a phone.
2. Enter the prompt's number (the number after `#` in the list) and press [[#]].
3. Speak after the beep and finish with [[#]].
4. [[1]] listen, [[2]] save, [[3]] record again.

The recording is saved in the extension's language.

### Create from text {#tts}
<!-- keywords: text-to-speech, speech synthesis, computer voice, read aloud -->

**From text** creates the prompt with the operating system's speech output: on Windows with the built-in Windows voices, on Linux with `pico2wave` or `espeak-ng` if installed. Nothing is sent to the internet. Whether text-to-speech is available is shown at the bottom right of the page. You can change the text later and create the prompt again.

> [!TIP]
> A computer voice is quick to make and fine for a start. For a professional impression, a real recording is worth it.

✕ removes a language's file. **Edit** changes the name and usage or deletes the prompt, as long as it isn't used anywhere.

## Built-in system prompts {#system}

The PBX comes with all standard prompts in German and English, spoken by natural-sounding neural voices, for example "Please hold the line", "This input is invalid", the mailbox menus and numbers. Under **Built-in system prompts** you can listen to each one. They cannot be changed. Where you have your own prompt (queue greeting, mailbox, voice menu), it replaces the system prompt.

## Hold music {#wartemusik}
<!-- keywords: music, waiting music, hold, music on hold, MoH, playlist, interjection -->

Hold music is organized as a list of tracks (a playlist). Without your own hold music the built-in tune plays.

1. Create a **New playlist**, for example "Spring hold music".
2. Turn **Shuffle** on or off (otherwise in order).
3. Optionally choose an **Interjection** and set **Every … seconds**, for example "We'll be with you shortly" every 45 seconds.
4. Add WAV or MP3 files in the list with **Upload track**.

Every playlist can run in a [queue](queues) or as music on hold.

### Music on hold {#halten}

On the right under **Music on hold** you choose what the other party hears when you put them on hold or transfer them: the built-in music or one of your playlists.

> [!WARNING]
> Music played in public (including on hold) may require fees to collecting societies such as GEMA, PRS or ASCAP. Use royalty-free music or the built-in tune.

## Phone codes {#codes}

On the right are the most important codes for prompts: `*97` listen to voicemail, `*98` record a prompt, `*45`/`*46` log in and out of queues, `*47` pause. All codes are listed in [On the phone](phone-usage).
