# Trunks: connecting a SIP provider

A trunk is your SIP account at a telephone provider. The PBX registers there and uses it for
outside calls.

## Set up

1. **Trunks & routing → New trunk.** Enter what the provider gives you:
   - **Server (registrar)** and, if different, **domain** and **proxy**
   - **User name** (often the phone number or a SIP ID) and **password**
   - **Auth user name**, only if the provider names a separate one
   - **Base number** for a trunk with a number block (DID), e.g. `+49 30 123456`
   - **Number format** the provider expects (`+49…`, `49…` or `030…`)
2. Save. The state changes to **Registered** (green). If not, the red state shows the provider's
   answer; "Test" registers again.
3. **Outbound route:** prefix `0` → this trunk. Dial `0` + number on a phone.
4. **Inbound route:** number `*` (everything else) → an extension, group, chain, queue or voice
   menu. With a number block, `…123456-25` rings extension 25 automatically.

## Provider notes

The values below are examples of where to look. Providers change their settings; the
provider's customer portal or setup guide is always right.

| Provider | Registrar | User name | Notes |
|---|---|---|---|
| sipgate basic / team | `sipgate.de` | SIP ID (e.g. `1234567e0`) | SIP ID and password are in the web portal |
| sipgate trunking | `sipconnect.sipgate.de` | trunk ID from the portal | number block: set the base number |
| Telekom (private/DeutschlandLAN) | `tel.t-online.de` | phone number with area code | auth user = Telekom login (email) |
| Telekom CompanyFlex | from the Telekom business portal | from the portal | may require TLS; check the portal |
| Other providers | from the provider | from the provider | look for "SIP data", "SIP credentials" or "third-party PBX" |

## Checklist

- Turn off **SIP ALG** in the router (it breaks SIP).
- Calls connect but there is **no audio**: the router must let RTP (UDP 10000–10999) through, and
  behind NAT the public IP belongs under **Settings → System**.
- Incoming calls are only accepted from the provider's IP addresses.
- Emergency numbers 110 and 112 always work, with or without the prefix.
- For details set the log area `sip` to *debug* on the **Logs** page and repeat the call.
