# Troubleshooting

Here are the most common problems with their causes, from most to least likely. A look at the [Logs](logs) almost always helps: for phone or provider problems, set the area `sip` to **Debug** and try again.

<!-- keywords: problem, error, doesn't work, not working, FAQ, help, fault, broken, support -->

## The web interface doesn't open {#weboberflaeche}
<!-- keywords: page doesn't load, not reachable, localhost, browser, 8080 -->

- Is the PBX running? The console window must be open. If it shows an error such as "address already in use", another program uses port 8080. Stop it or change the port in `data\capypbx.json` (`"http": {"listen": ":8081"}`).
- Try `http://localhost:8080` on the PBX's own PC. If that works but not from another PC, the Windows firewall is blocking. See [Firewall](installation#firewall).
- If the port was changed in [Settings](settings#netzwerk), the new one applies after the restart.
- After several wrong passwords your IP address is banned, and the page doesn't answer at all. Wait for the ban to end or lift it under [Security](security#sperren) on the PBX's PC.

## Sign-in fails / forgot password {#anmeldung}
<!-- keywords: wrong password, login doesn't work, admin password, locked out -->

- Mind upper and lower case. User name and password are case-sensitive.
- On the first start the password for `admin` is in `data\ADMIN-PASSWORD.txt`.
- Another administrator can set a new password for you under [Users](users#bearbeiten).
- After 5 failed attempts in 10 minutes you are banned for 15 minutes. On the PBX's PC (`localhost`) you are never banned.

## A phone doesn't register {#telefon-offline}
<!-- keywords: phone offline, grey, registration, registration failed, 401, 403, not registered -->

The extension shows **Offline** (grey). Check in this order:

1. **Banned?** Is the phone's IP address listed under [Security](security#sperren)? Then the password was wrong. Correct the password first, then unban.
2. **Password and user:** The user name is the extension number, the password is shown under [SIP credentials](extensions#passwort). Phones set up by the PBX get both automatically.
3. **Extension active?** A disabled extension accepts no registration.
4. **Network:** Does the phone reach the PBX? The PBX address must be right, and the firewall must let UDP 5060 through.
5. **Logs:** area `sip`, search for the number. If nothing arrives, it's the network. If it says "wrong password", it's the password.

## A Yealink phone doesn't set itself up {#provisionierung}
<!-- keywords: provisioning doesn't work, auto provision, phone doesn't appear, not assigned, plug and play -->

- Does the phone appear on the [Phones](phones#liste) page? If not, it hasn't found the PBX. Plug and play only works in the same network segment and with factory settings. Otherwise enter the provisioning address via DHCP option 66 or by hand (see [How a phone finds the PBX](phones#finden)).
- If it is listed as **Not assigned**, only the extension is missing. [Assign it](phones#zuweisen).
- If the provisioning address was regenerated, all phones need the new one.
- In the [Logs](logs), the area `provisioning` shows whether and when the phone fetched its file.

## I hear nothing, or only one side hears the other {#kein-ton}
<!-- keywords: one-way audio, no audio, no sound, silence, RTP, NAT -->

This is almost always a network problem (NAT/firewall) with the audio packets (RTP):

- The Windows firewall must let UDP 10000–10999 through. The program rule from [Installation](installation#firewall) takes care of that.
- Turn off **SIP ALG** in the router.
- For external calls through the provider or phones in a home office: enter the **Public IP address** under [Settings](settings#netzwerk).
- Do the codecs match? Phone and PBX need at least one in common, see [Codecs](extensions#codecs).

## Calls drop after about 30 seconds {#abbruch}
<!-- keywords: drops after 30 seconds, call disconnected, ACK -->

A typical sign of SIP ALG in the router or a firewall that doesn't let SIP responses through. Turn off SIP ALG and check the firewall rule. A wrong **Public IP address** can also be the cause.

## The trunk is red (Failed) {#trunk-fehler}
<!-- keywords: trunk failed, provider, carrier, 401 Unauthorized, 403 Forbidden, timeout, provider registration -->

- **401 Unauthorized** or **403 Forbidden:** user name, password or registrar are wrong. Copy the data exactly as the provider gives it. See [Trunks](trunks#felder) and the [provider examples](trunks#anbieter).
- **Timeout / no answer:** Can the PBX reach the internet? Is the server name right? Some providers only allow registrations from their own network (for example only through their own DSL line).
- **Test** on the Trunks page re-registers at once and shows the answer.

## Calls from outside don't arrive {#eingehend}
<!-- keywords: inbound, nobody rings, call doesn't arrive, busy from outside, 404 -->

- Is the trunk **Registered**? Without registration the provider sends no calls.
- Is there a matching [inbound route](routing#eingehend)? Without one the PBX rejects the call. A route with the number `*` catches everything.
- Is a [time rule](timectl#regeln) active right now that sends the call somewhere else, for example to voicemail?
- In the logs (area `sip`) you see which number the provider sends. It must match the route.

## Outside calls don't work {#ausgehend}
<!-- keywords: dial out, outside line, outbound, no connection, call outside, not allowed, 403 -->

- Is there an [outbound route](routing#ausgehend) whose prefix matches the dialled number (for example `0`)?
- May the extension call the target? See [May call](extensions#berechtigungen). International, mobile and premium numbers are enabled separately.
- Is the trunk registered and does it have free channels?
- If the provider rejects the caller number, check the [Outgoing caller ID](extensions#rufnummer).

## The person called sees the wrong number {#rufnummer}
<!-- keywords: wrong number, CLIP, caller ID, withheld, presented number -->

The number the person called sees is the extension's [Outgoing caller ID](extensions#rufnummer) or the trunk's main number. The provider must allow the number. Many providers replace unknown numbers with the main number.

## A call doesn't ring everyone in the group {#gruppe}
<!-- keywords: group doesn't ring, member, do not disturb -->

- Extensions with **Do not disturb** or without a registered phone are skipped.
- With the strategies "one after another" and "round robin" only one phone rings at a time. See [Groups](groups).
- If the member is on a call right now, it doesn't ring there.

## The message lamp doesn't light / stays lit {#lampe}
<!-- keywords: MWI, lamp, message, flashing -->

See [Message lamp](voicemail#lampe). The lamp shows unheard messages of the mailbox belonging to the extension. As soon as all are marked as read, it goes off.

## Voicemail emails don't arrive {#email}
<!-- keywords: email not arriving, SMTP, mail, spam -->

- Is the [mail server](voicemail#mailserver) set up? **Test email** shows at once whether it works.
- Does the mailbox have an email address?
- Look in the spam folder. The sender should be an address the mail server is allowed to send from.

## Prompts sound bad or don't play {#ansage}
<!-- keywords: prompt too quiet, distorted, MP3, WAV, prompt missing -->

The PBX converts uploaded WAV and MP3 files to the phone format itself. Very quiet or clipped recordings stay that way on the phone. If a prompt is missing in the caller's language, another language is used. See [Prompts & music](audio).

## I banned myself {#gesperrt}
<!-- keywords: locked out, IP banned, lift ban -->

On the PBX's own PC you are never banned: open `http://localhost:8080` there and **Unban** under [Security](security#sperren). Put your office network on the [allow list](security#ausnahmen) so it doesn't happen again.

## The PBX doesn't start {#start}
<!-- keywords: doesn't start, window closes, crash, startup error -->

Start `capypbx.exe` from a command prompt (`cmd`) so the error message stays visible. Common causes:

- A port is in use (`address already in use`): another program uses it, often a second instance of the PBX or other phone software.
- The data folder is read-only: the PBX needs write access to `data`.
- `capypbx.json` contains a typo: rename the file, and the PBX creates a new one with defaults when it starts.

## I'm stuck {#support}

Export the log (with `sip` on Debug) under [Logs → Export](logs#export) and send it with a short description to your contact person. The version number is shown on the [overview](dashboard) below the title.
