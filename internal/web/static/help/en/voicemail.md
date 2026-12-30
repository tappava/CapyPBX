# Voicemail

The PBX has built-in answering machines (mailboxes). A mailbox can belong to an extension and answer when nobody picks up there, or have its own number, for example `800` for support. New messages light the message lamp on the phone, arrive by email if you like, and can be listened to here in the browser or on the phone.

![Voicemail](img/en-voicemail.webp "Messages at the top, mailboxes below, on the right the mail server for sending emails.")

<!-- keywords: voicemail, mailbox, answering machine, voice message, leave a message, listen to voicemail -->

## Create a mailbox {#anlegen}

**New mailbox** opens the dialog:

![Edit mailbox](img/en-mailbox-dialog.webp "A mailbox belongs to an extension or has its own number.")

| Field | Meaning |
|---|---|
| **Belongs to** | An **extension**: the mailbox answers for this extension and uses its number. Or **Separate mailbox with its own number**: a standalone mailbox that can be called directly. |
| **Number** | Only with its own number: 2 to 6 digits. |
| **Name** | Shown in lists and in the email. |
| **Email** | New messages go to this address. Empty = no email. |
| **Attach recording to the email** | The message comes along as a WAV file. |
| **Delete after sending the email** | The message is not kept in the PBX. Only sensible if the email arrives reliably. |
| **Greeting** | Your own prompt from [Prompts & music](audio) or the default greeting, which says the person cannot be reached and asks the caller to leave a message after the tone. The greeting can also be recorded on the phone. |
| **Maximum length (s)** | Longest message in seconds. |
| **PIN for *97** | 4 to 12 digits for listening on the phone. Leaving it empty keeps an existing PIN. |
| **Enabled (answers when nobody picks up)** | When off, the mailbox takes no messages. |

## When does the mailbox answer? {#wann}
<!-- keywords: after seconds, ring time, busy, offline -->

- **Mailbox of an extension:** When a call made directly to the extension isn't answered and no [forwarding](extensions#weiterleiten) applies. It answers after the "No answer after" time (default 20 seconds), at once when busy, on "Do not disturb" or when no phone is registered.
- **Mailbox with its own number:** As soon as it is called, internally by its number or as the target of a route, chain, queue (overflow), voice menu or time rule.

The caller hears the greeting (any key skips it), then a beep, and speaks. [[#]] or hanging up ends the recording. After 10 seconds of silence or at the maximum length it ends by itself. Messages shorter than one second are not saved.

## Messages in the browser {#nachrichten}

The **Messages** list shows all messages, new ones in bold and first. For each you see the caller (name from the [phonebook](phonebook) if known), mailbox, time, length and whether it was sent by email.

- ▶ plays the message right in the browser.
- **Mark read / Mark unread** changes the status. This also switches the message lamp on the phone.
- ✕ deletes the message after asking.

## Listening on the phone (*97) {#abhoeren}
<!-- keywords: *97, listen, PIN, record greeting, remote access -->

| Dial | Effect |
|---|---|
| `*97` | your own mailbox (the one of your extension) |
| `*97800` | listen to mailbox 800 (PIN required) |

1. If the mailbox has a PIN, the PBX asks for it. Finish the PIN with [[#]]. For other people's mailboxes the PIN is always required.
2. The PBX says how many new messages there are. Then:
   - [[1]] listen to messages
   - [[2]] record your own greeting
3. While listening, after each message: [[1]] repeat, [[7]] delete, [[9]] next message.
4. When recording the greeting: speak after the tone, finish with [[#]], then [[1]] listen, [[2]] save, [[3]] record again.

> [!WARNING]
> Three wrong PINs ban the address for a while, see [Security](security). This protects against guessing PINs.

## Message lamp (MWI) {#lampe}

When there are unheard messages, the message lamp lights up on the extension's phone, and many phones show the number. The message key on Yealink phones dials `*97` automatically.

## Mail server for emails {#mailserver}
<!-- keywords: SMTP, sending email, mail server, test email, STARTTLS, Gmail, Office 365 -->

For messages to arrive by email, the PBX needs a mail server (SMTP). Enter it on the right of the page:

| Field | Example |
|---|---|
| **Mail server** | `smtp.example.com` |
| **Port** | 587 (STARTTLS), 465 (TLS) or 25 (unencrypted) |
| **Encryption** | STARTTLS, TLS or unencrypted |
| **User / Password** | Login of the mailbox that sends. A saved password is not shown; leaving it empty keeps it. |
| **Sender** | Address shown as the sender, for example `pbx@example.com` |

**Test email** sends a test message to an address of your choice. If it doesn't arrive, the reason is in the error message and in the [Log](logs).

> [!TIP]
> Many providers (for example Microsoft 365 or Gmail) require a separate app password for programs instead of the normal password.
