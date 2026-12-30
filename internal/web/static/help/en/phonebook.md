# Phonebook

The phonebook is shared by everyone. Contacts appear in the directory of all phones, incoming calls show the name instead of the number, every contact can get a speed dial, and important callers can be routed directly to a certain person as VIPs.

![Phonebook](img/en-phonebook.webp "Contacts with category, numbers and speed dial. At the top: search, category filter, import and export.")

<!-- keywords: contacts, address book, directory, caller name, caller ID, CSV, vCard, Outlook, import, export, speed dial, VIP -->

## Add contacts {#anlegen}

**New contact** opens the dialog:

![Edit contact](img/en-contact-dialog.webp "A contact with up to three numbers, speed dial and VIP routing.")

| Field | Meaning |
|---|---|
| **Name** | Required, for example the person or "Head office". |
| **Company** | Optional, shown in addition. |
| **Phone**, **Mobile**, **Other** | Up to three numbers, at least one. Any notation works: `030 1234567`, `+49 30 1234567` and `0049301234567` are all recognized. |
| **Email** | For information only. |
| **Category** | For example "Customer" or "Supplier". You can filter by it. |
| **Speed dial** | 1 to 3 digits, see below. |
| **VIP: route calls directly to** | See [VIP routing](#vip). |

## Search and filter {#suchen}

The search field finds contacts by name, company or number. Next to it you filter by **Category**.

## Caller names {#namensanzeige}

When a number from the phonebook calls, the phone shows the contact's name. The name also appears in the call log, an extension's recent calls and voicemail messages.

## Speed dial {#kurzwahl}
<!-- keywords: speed dial, *0, abbreviated dialing -->

If a contact has a speed dial, for example `12`, you dial `*0` followed by the speed dial on any phone, so `*012`. The PBX then dials the contact's first number to the outside. Each speed dial exists only once.

## VIP routing {#vip}
<!-- keywords: VIP, boss, key customer, put straight through, priority -->

Under **VIP: route calls directly to** you choose a target: an extension, group, chain, queue, voice menu, mailbox or an **External number**. When this contact calls from outside, the call bypasses the normal inbound routes (including their time rules) and goes straight there. Example: your most important customer always reaches their account manager directly, without the voice menu.

## Import {#import}
<!-- keywords: import, CSV, vCard, vcf, Outlook, Google contacts, Excel -->

**Import** reads a file:

- **CSV** with comma or semicolon as separator, for example from Outlook, Excel or Google Contacts. The first line must contain the column names. English and German names are recognized, such as "Name", "First Name"/"Last Name", "Company", "Business Phone", "Mobile Phone", "Home Phone", "E-mail Address", "Category", "Speed dial".
- **vCard** (`.vcf`) with one or many contacts.

Then the PBX asks whether to delete the existing contacts first (**OK**) or add the new ones (**Cancel**). At the end it shows how many were imported and how many skipped (for example entries without a number).

## Export {#export}

**Export CSV** and **Export vCard** download the whole phonebook, for example as a backup or for your mobile.

## On the phones {#telefone}

Provisioned Yealink phones show the phonebook under *Directory → CapyPBX* (remote phonebook). It is reloaded regularly. When you dial from the directory, external numbers automatically get the outside line prefix (set under [Phones → Settings](phones#einstellungen)).
