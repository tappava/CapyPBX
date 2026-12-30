# Trunks (phone providers)

A trunk is your SIP account with a phone provider, for example Deutsche Telekom, sipgate or another provider. The PBX registers there and runs all calls to and from the outside through it. You can have several trunks, for example a main line and a cheaper second provider.

![Trunks & routing](img/en-trunks.webp "Trunks with status at the top, outbound and inbound routes below.")

<!-- keywords: provider, carrier, SIP trunk, outside line, Telekom, sipgate, line, registrar, ITSP -->

## Create a trunk {#anlegen}

1. Find the **SIP credentials** in your provider's customer portal (often called "SIP data", "credentials for a PBX" or "third-party PBX").
2. Open **Trunks & routing → New trunk** and enter them.
3. **Save.** The PBX registers immediately. The status switches to **Registered** (green) or **Failed** (red, with the provider's answer).
4. Then create at least one [outbound and one inbound route](routing).

![Edit trunk](img/en-trunk-dialog.webp "The provider's credentials and the number format.")

## The fields {#felder}

### Connection {#verbindung}

| Field | Meaning |
|---|---|
| **Name** | Your choice, for example "Telekom". |
| **Server (registrar)** | The provider's address, for example `tel.t-online.de` or `sipgate.de`. |
| **Port** | Usually 5060, with TLS usually 5061. |
| **Transport** | UDP (default with most providers), TCP or TLS (encrypted). |
| **Domain** | Only if the provider names a separate domain for registration. Empty = same as server. |
| **Username** | Often the phone number (for example `4930123456` or `030123456`) or a SIP ID (`1234567e0`). |
| **Auth username** | Only if the provider names a different name for authentication (auth user), at Telekom for example the email address. |
| **Password** | The SIP password. When editing, leave it empty to keep it. |
| **Register with the provider** | Normally on. Off only for providers that recognize the PBX by its fixed IP address (the status is then "No registration"). |
| **Registration interval (seconds)** | How often the registration is renewed, default 600. |
| **Max. calls** | How many calls may run over this trunk at the same time. 0 = unlimited. With more calls the trunk is "busy". |
| **Active** | Off: the trunk unregisters and is not used. |

### Numbers {#rufnummern}
<!-- keywords: number format, E.164, +49, country code, area code, base number, DID, DDI, direct inward dialing -->

| Field | Meaning |
|---|---|
| **Base number** | Only for a **DID block** (a line with direct dial-in): the number without extension, for example `+49 30 123456`. Then `…123456-25` automatically rings extension 25 (see [Routing](routing#durchwahl)). |
| **Outgoing caller ID** | The number people called see if the extension has none of its own. |
| **Country code** | For example `49` for Germany, `43` Austria, `41` Switzerland, `44` UK. |
| **Area code without 0** | For example `30` for Berlin. Then local calls work without the area code. |
| **Number format to provider** | The form in which the provider expects target numbers: `+4930123456`, `4930123456` or `030123456`. The PBX converts every dialled number. If in doubt, `+49…`. |
| **Prefix for call back** | Added in front of incoming numbers, usually `0`. Then the phones' call lists show `00301234567`, and calling back from the list works with one key press. |

## The status {#status}
<!-- keywords: registered, failed, 401, 403, registration failed, trunk red -->

| Status | Meaning |
|---|---|
| **Registered** (green) | All fine, the registration is valid. |
| **Registering** | The PBX is trying right now. |
| **Failed** (red) | The provider rejected it or cannot be reached. Its answer is shown below, for example "401 Unauthorized" (username or password wrong) or "403 Forbidden". The PBX keeps trying at intervals. |
| **No registration** | "Register with the provider" is off. |
| **Disabled** | The trunk is not active. |

The **Calls** column shows how many calls are running and how many are allowed.

**Test** re-registers the trunk at once and shows the result.

## Provider examples {#anbieter}
<!-- keywords: Telekom, sipgate, CompanyFlex, DeutschlandLAN, MagentaZuhause, 1&1, Vodafone, easybell, Placetel -->

These are examples of where to look. The provider's customer portal is always binding.

| Provider | Server | Username | Notes |
|---|---|---|---|
| sipgate basic / team | `sipgate.de` | SIP ID, for example `1234567e0` | SIP ID and password are in the web portal |
| sipgate trunking | `sipconnect.sipgate.de` | Trunk ID from the portal | enter the base number |
| Telekom (consumer, DeutschlandLAN) | `tel.t-online.de` | number with area code | auth username = Telekom login (email) |
| Telekom CompanyFlex | as in the business customer portal | as in the portal | sometimes requires TLS |
| others | as given by the provider | as given by the provider | look for "SIP data", "SIP credentials", "PBX" |

## Important for the router {#router}
<!-- keywords: SIP ALG, router, Fritzbox, port forwarding, NAT, no audio, one-way audio -->

- Turn off **SIP ALG** (often called "SIP helper") in the router. It alters SIP messages and is the most common cause of problems.
- Calls connect but you **hear nothing**: the router must let the audio (UDP 10000 to 10999) through, and behind NAT the public IP belongs under [Settings → System](settings#netzwerk).
- The PBX only accepts incoming calls from the provider's IP addresses. It learns them from DNS and the registration.

## Delete a trunk {#loeschen}

**Delete** removes the trunk and all outbound routes that use it.
