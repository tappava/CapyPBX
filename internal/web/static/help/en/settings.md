# Settings: system and certificate

**Settings** holds the PBX's basic settings, split into tabs: **System**, **Users**, **API keys**, **AI agents**, **Codes**, **Recording**, **Certificate** and **Backups**. This chapter describes System, Codes and Certificate. The other tabs have their own chapters: [Users](users), [API keys](api), [AI agents](agents), [Call recording](recording) and [Backups](backups).

Only administrators can see and change the settings.

![Settings, System tab](img/en-settings-system.webp "Network and ports, general settings and the update check on the right.")

<!-- keywords: configuration, setup, system, options, capypbx.json -->

## Network and ports {#netzwerk}
<!-- keywords: change port, 8080, 5060, 5061, RTP, NAT, public IP, external IP, address, listen -->

| Field | Meaning | Default |
|---|---|---|
| **Web UI and API** | Address and port of the web interface. The phones also fetch their configuration here. | `:8080` |
| **SIP (UDP and TCP)** | Port where phones and providers reach the PBX. | `:5060` |
| **SIP over TLS** | Encrypted SIP port. Empty = off. | `:5061` |
| **RTP ports from / to** | Range for the audio. Every audio connection needs two ports. 1000 ports are enough for several hundred simultaneous calls. | 10000 to 10999 |
| **Public IP address** | Only needed if phones or the provider reach the PBX over the internet and the PBX is behind a router (NAT). "automatic" leaves the field empty. | empty |

The form is always `address:port`. `:8080` means: all network cards, port 8080. With `192.168.1.10:8080` the PBX only listens on that one address.

> [!WARNING]
> After changing ports, the firewall and router must match. If you change the web interface port, after the restart you only reach it on the new port. Phones that fetch their configuration on the old port must be pointed at the PBX again (see [Phones](phones#finden)). The list of all ports is under [Installation → Firewall](installation#firewall).

## General {#allgemein}
<!-- keywords: language, default language, keep logs, console -->

| Field | Meaning |
|---|---|
| **Default language** | Language of the sign-in page, of new users and of the prompts for external callers. Every user can still set the interface to their own language. |
| **Keep logs (days)** | How long the log files in `data\logs` are kept. Default: 30 days. |
| **Also show the log in the console window** | Also writes everything to the black window the PBX runs in. |

## Save and restart {#neustart}
<!-- keywords: restart, reboot, takes effect after restart -->

**Save** writes the settings to the file `data\capypbx.json`. Ports and addresses only take effect after a restart. The page then shows the notice "Saved changes take effect after a restart." with a button for it.

**Restart** restarts the PBX in the same window. It takes a few seconds. Ongoing calls are dropped, phones register again by themselves. The page reloads as soon as the PBX is back.

## Updates {#updates}
<!-- keywords: update, upgrade, new version, GitHub, check version -->

The update check is on the right of the System tab. If **Check for new versions once a day** is on, the PBX asks GitHub whether a newer version exists. Nothing is downloaded or installed, only the version number is checked. If there is a new version, a notice appears here and on the [overview](dashboard#update).

**Check now** asks right away. How to update is described under [Installation → Update](installation#update).

## Codes {#codes}
<!-- keywords: feature codes, star codes, codes, change, switch off, *21, *76 -->

The **Codes** tab lists all of the PBX's feature codes: forwarding, do not disturb, withholding the number, blocking a caller, voicemail, queues, pickup, speed dial and the code for recording during a call. Every row has:

- **Code:** freely chosen, starts with `*` or `#`, followed by up to five digits, `*` or `#`.
- **On:** switched-off codes do nothing.
- **Default:** the original code. The suffix shows whether a number follows, for example "+ target (optional)" for forwarding.

No active code may be the start of another one (`*7` and `*76` at the same time do not work); otherwise the PBX refuses to save and names both codes. The code for recording during a call does not count, because it is keyed during a call, not dialed.

The codes apply right after saving. Automatically provisioned [phones](phones) get matching keys at their next check (do not disturb, forwarding, pickup, voicemail). **Restore defaults** resets all codes. A printable overview is under [On the phone](phone-usage#codes).

## Certificate for SIP over TLS {#certificate}
<!-- keywords: TLS, SSL, certificate, PEM, Let's Encrypt, encrypted, SIPS, port 5061, self-signed -->

![Certificate tab](img/en-settings-certificate.webp "The current certificate and the field for your own.")

With TLS, credentials and phone numbers are encrypted on the way between phone and PBX. On the first start the PBX creates a certificate itself (**Self-signed**). That's enough on your own network. Phones on the internet need a certificate issued for the PBX's name, for example `pbx.example.com`.

At the top you see the current certificate with **Subject**, **Issuer**, **Valid for** (names), **Valid until** and the days left.

To install your own certificate:

1. Paste the certificate under **Certificate (PEM)**, followed by the intermediate certificates. The text starts with `-----BEGIN CERTIFICATE-----`.
2. Paste the matching key under **Private key (PEM)** (`-----BEGIN PRIVATE KEY-----` or `-----BEGIN RSA PRIVATE KEY-----`).
3. **Install.** The PBX checks that both belong together. The certificate takes effect after a [restart](#neustart).

**Back to the generated one** removes your own certificate again.

> [!TIP]
> The certificate expires. Put the "Valid until" date in your calendar so you install a new one in time. Certificate and key are part of every [backup](backups).

For a phone to use TLS, it must be set to port 5061 with transport TLS. How to set up a phone by hand is described under [Extensions](extensions#von-hand).
