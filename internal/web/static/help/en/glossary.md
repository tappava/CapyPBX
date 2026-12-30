# Glossary

Short explanations of the technical terms used in the PBX and in this help.

<!-- keywords: glossary, dictionary, term, explanation, abbreviation, what is, what does mean -->

| Term | Explanation |
|---|---|
| **Agent** | An employee who answers calls from a [queue](queues). They can log in and out and take a pause. |
| **API** | Programming interface through which other programs control the PBX. See [API](api). |
| **BLF** | Busy lamp field: keys on the phone whose lamp shows whether a colleague is on the phone. See [Line keys](linekeys). |
| **Block list** | Numbers whose calls the PBX turns away. See [Block list](security#sperrliste). |
| **Call chain** | Several steps one after another: first A rings, then B, then voicemail. See [Call chains](chains). |
| **Call park** | Putting a call on a parking slot (for example `71`) so any phone can take it. See [Park a call](phone-usage#parken). |
| **Caller ID / CLIP** | The number shown to the person called. See [Outgoing caller ID](extensions#rufnummer). |
| **CIDR** | Notation for a network, for example `192.168.1.0/24` for all addresses from 192.168.1.0 to 192.168.1.255. |
| **CLIR** | Withholding your number: the person called sees "anonymous". See [Withhold your number](phone-usage#unterdruecken). |
| **Codec** | Method for transmitting speech digitally. G.722 sounds better (HD), G.711 (PCMA/PCMU) works everywhere, Opus is economical. See [Codecs](extensions#codecs). |
| **Conference room** | A number where several callers talk with each other. See [Conference rooms](conferences). |
| **DHCP option 66** | A router setting that tells new phones where to fetch their configuration. See [Phones](phones#finden). |
| **DID / direct dial-in** | An outside number of its own for an extension, for example +49 89 1234-101. See [DID](routing#durchwahl). |
| **DND** | Do not disturb. Calls are treated as busy. |
| **Extension** | An internal number with a phone, for example 101. See [Extensions](extensions). |
| **Fail2ban** | Protection that bans IP addresses after too many failed attempts. See [Security](security). |
| **Feature code** | A key sequence with `*` or `#` that starts a function of the PBX, for example `*76` for do not disturb. Configurable under [Codes](settings#codes). |
| **Firmware** | The software inside the phone itself. The PBX can distribute it, see [Models and firmware](phones#firmware). |
| **Group** | Several extensions under one number, for example sales. See [Groups](groups). |
| **Hold music** | Music a caller hears while on hold or waiting. |
| **IVR / voice menu** | "For sales, press 1 …". See [Voice menus](ivr). |
| **MAC address** | The fixed hardware address of a phone, printed on the sticker underneath. The PBX recognizes the device by it. |
| **Mailbox** | An answering machine in the PBX. See [Voicemail](voicemail). |
| **MWI** | Message waiting indicator, the message lamp on the phone. |
| **NAT** | A router hiding several devices behind one public IP address. The cause of many audio problems, see [Troubleshooting](troubleshooting#kein-ton). |
| **Outside line prefix** | The digit dialled before an external number, usually `0`. Set in the [outbound routes](routing#ausgehend). |
| **Pickup** | Answering a call ringing at a colleague's phone on your own phone. See [Pickup](phone-usage#heranholen). |
| **Provisioning** | The automatic setup of the phones by the PBX. See [Phones](phones). |
| **Queue** | Callers wait with music until an agent is free. See [Queues](queues). |
| **Register** | A phone or the PBX signs in with user and password so it can receive calls. |
| **Route** | A rule for where calls go: [outbound](routing#ausgehend) to which trunk, [inbound](routing#eingehend) to which target. |
| **RTP** | The protocol that carries the actual voice, on the RTP ports. |
| **Schedule / time rule** | Opening hours and exceptions after which calls are routed differently. See [Time control](timectl). |
| **Service level** | Share of callers in a queue answered within a target time. |
| **SIP** | Session Initiation Protocol, the language phones, PBX and provider use to talk to each other. |
| **SIP ALG** | Router feature that alters SIP and often causes trouble. Should be off. |
| **Template** | Shared keys and custom settings for several extensions and phones. See [Templates](phones#vorlagen). |
| **TLS** | Encryption of the SIP connection, see [Certificate](settings#certificate). |
| **Toggle** | Switching back and forth between two calls. |
| **Transfer** | Passing a call on to a colleague, with or without announcing it. See [Transfer](phone-usage#vermitteln). |
| **Trunk** | The connection to a phone provider through which outside calls go. See [Trunks](trunks). |
| **TTS** | Text to speech: creating a prompt from written text. See [Prompts & music](audio). |
