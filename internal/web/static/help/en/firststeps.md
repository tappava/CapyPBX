# First steps

This chapter takes you from the first start to the first outside call. Every step points to the chapter with all the details.

<!-- keywords: quick start, setup, getting started, commissioning, checklist, tutorial -->

## 1. Start the program {#starten}

1. Unpack the ZIP package into a permanent folder, for example `D:\CapyPBX`.
2. Double-click `capypbx.exe`. A console window shows the address, and the browser opens `http://localhost:8080`.
3. Windows may ask whether the program may use the network. Allow access for **private networks**.

The PBX runs as long as the window is open. How to start it automatically is described under [Installation & operation](installation#autostart).

## 2. Sign in and change the password {#anmelden}

On the first start the PBX creates the user **admin** with a random password. It is shown in the console window and stored in the file `data\ADMIN-PASSWORD.txt`.

![The sign-in page](img/en-login.webp "The sign-in page. At the bottom you choose the language of the interface.")

1. Sign in with `admin` and this password.
2. Open **Settings → Users** and give the administrator a password of your own (at least 10 characters). See [Users & roles](users).
3. Then delete the file `ADMIN-PASSWORD.txt`.

## 3. Check the network {#netzwerk}

- Give the PC a **fixed IP address**, easiest as a DHCP reservation in the router. Otherwise the phones may not find the PBX after a restart.
- If phones outside the office (home office) or a provider without registration should reach the PBX, enter the public IP under **Settings → System**. See [Settings](settings#netzwerk).
- Which ports must be open in the firewall is listed under [Installation & operation](installation#firewall).

## 4. Create extensions {#nebenstellen}

Under **Extensions → New extension**, create a number for every person or phone, for example 101, 102, 103. The PBX generates the SIP password itself. All fields are explained in [Extensions](extensions).

## 5. Connect phones {#telefone}

Yealink phones set themselves up:

1. Reset the phone to factory settings and plug it into the network. On the same network it finds the PBX by itself (plug and play).
2. It appears under **Phones** as "Not assigned".
3. Click **Edit**, choose the extension and save. Within two minutes the phone loads its account, keys, phonebook and time and registers.

Other ways (DHCP option 66, entering the address by hand, phones from other vendors) are described in [Phones](phones).

## 6. Test internally {#intern-testen}

Call 102 from 101. On the **Extensions** page the status changes live from "Available" to "Ringing" to "On a call".

## 7. Connect your phone provider {#anbieter}

Under **Trunks & routing → New trunk**, enter your SIP account. You find the credentials in your provider's customer portal. After saving, the status should switch to **Registered** (green). See [Trunks](trunks).

## 8. Set up outbound and inbound routing {#routen}

1. **Outbound route:** prefix `0` → your trunk, "Remove prefix before dialling out" on. Then you dial `0` + number on the phone.
2. **Inbound route:** number `*` (all others) → for example the group "Reception", a voice menu or a call chain.

Everything about this is in [Routing](routing). Emergency numbers 110 and 112 always work, even without a prefix.

## 9. Add comfort features {#komfort}

Now the PBX is ready for use. Depending on your needs, continue with:

- [Groups](groups) and [call chains](chains), so calls reach the right people,
- [Voicemail](voicemail) with email delivery,
- a [voice menu](ivr) and a [queue](queues) for the main number,
- [Time control](timectl) for closing time, public holidays and company holidays,
- [Phonebook](phonebook) and [line keys](linekeys) for the phones.

## 10. Turn on backups {#sicherung}

Open **Settings → Backups**, choose a target (for example a network share) and turn on the daily backup. See [Backups](backups).

> [!WARNING]
> Without a backup, a disk failure loses all settings, messages and prompts. Set it up on the very first day.
