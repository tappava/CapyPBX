# Backups

The PBX backs itself up, every night if you like, encrypted and to several places at once. A backup contains everything needed to rebuild the PBX exactly as it was on another PC. You find it under **Settings → Backups**.

![Settings, Backups tab](img/en-settings-backups.webp "Schedule and encryption, targets and the recent backups.")

<!-- keywords: backup, restore, NAS, network drive, SFTP, S3, MinIO, encrypt, tfabak, migrate, new PC -->

## What is backed up {#inhalt}

- the complete database: extensions, groups, chains, queues, voice menus, trunks, routing, time control, phones, phonebook, users, API keys, all prompts, hold music and voicemail messages,
- the master key `master.key`, which the PBX uses to encrypt passwords in the database,
- the settings file `capypbx.json`,
- the TLS certificates,
- optionally the phones' firmware files (**Include the phone firmware**, makes the backup much larger).

The log files are not backed up.

The backup is a single file named `capypbx-YYYY-MM-DD-HHMM.tfabak`. It is created while the PBX is running; calls are not disturbed.

## Schedule and encryption {#zeitplan}
<!-- keywords: automatic, daily, time, password, AES, retention, generations -->

**Schedule and encryption** opens the settings:

| Field | Meaning | Default |
|---|---|---|
| **Back up automatically** | One backup every day. | on |
| **Time** | When the backup runs. | 03:00 |
| **Keep daily / weekly / monthly** | How many backups are kept (see below). | 7 / 4 / 12 |
| **Include the phone firmware** | See above. | off |
| **Encryption password** | With a password every backup is encrypted with AES-256. Empty = not encrypted. | empty |

When changing settings, leave the password field empty to keep the current password. **Turn encryption off** removes it.

> [!WARNING]
> Without the password an encrypted backup cannot be restored, not even by the developer. Write it down and keep it separate from the PBX.

> [!TIP]
> Always encrypt when the backup leaves the computer (network share, SFTP, cloud). It contains passwords, call data and voice messages.

### How long backups are kept {#aufbewahren}
<!-- keywords: retention, grandfather father son, GFS, delete old backups -->

After every backup the PBX tidies up at each target (grandfather-father-son scheme). With the defaults it keeps:

- for each of the last **7 days** the newest backup of the day,
- for each of the last **4 weeks** the newest of the week,
- for each of the last **12 months** the newest of the month.

So about 20 files cover a whole year. The newest backup is always kept. The PBX never touches other files in the folder.

## Targets {#ziele}
<!-- keywords: target, storage location, network share, UNC, NAS, Synology, SFTP, S3, cloud, Backblaze, Wasabi, MinIO -->

Without a target of your own, backups go to the built-in folder `data\backups`, on the same computer. That doesn't help if the disk fails. So create at least one target on another device. With several targets, every backup is written to all of them.

**Add target** opens the window:

![Add target](img/en-backup-target.webp "A target has a type, a name and the credentials.")

| Type | Fields |
|---|---|
| **Folder / network share** | **Folder:** a folder on the computer (`D:\Backup`) or a network share (`\\nas\backup\capypbx`). The account the PBX runs under needs write access there. |
| **SFTP** | **Server**, **Port** (22), **User**, **Password** and/or **Private key** (OpenSSH or PEM format), **Folder on the server**, **Server fingerprint**. If the fingerprint is empty, the PBX remembers it on the first connection and checks it every time after that. |
| **S3 storage** | **Endpoint** (e.g. `s3.eu-central-1.amazonaws.com`), **Region**, **Bucket**, **Prefix** (sub-folder in the bucket), **Access key**, **Secret key**. For MinIO and similar servers turn on **Bucket in the path**. |

**Use this target** temporarily turns a target off without deleting it. Saved passwords and keys are not shown again; leaving them empty keeps them.

**Test** checks the connection and reports how many backups are already there. **Files** shows the backups at the target, with **Download** and **Restore**. When a target is removed, its files stay where they are.

## Back up now and check the result {#jetzt}
<!-- keywords: manual backup, backup now, failed, partial -->

**Back up now** makes a backup right away, for example before an update. The **Recent backups** list shows each run with time, trigger (scheduled or manual), size and status:

- **Successful:** all targets have the file.
- **Partial:** at least one target failed. **Result** shows which one and why.
- **Failed:** no target could be reached.

Details are also in the [Logs](logs) under the area `backup`.

## Restore {#wiederherstellen}
<!-- keywords: restore, roll back, import backup, migration, new computer, change server, before-restore -->

You can restore a backup from a target (via **Files**) or a downloaded file (**Restore → Upload a file**).

1. Choose the backup. If it is encrypted, the PBX asks for the password.
2. The PBX first shows the **Contents**: version, creation time and how many extensions, groups, trunks, messages etc. it contains. Nothing has been changed yet.
3. **Restore now.** The PBX restarts and takes over the backup in the process. Ongoing calls are dropped.

The previous state is not lost: afterwards it is in the folder `data\before-restore-<date-time>`. If something is wrong, you can copy it back by hand.

> [!TIP]
> **Moving to a new PC:** Start the PBX on the new PC, sign in as `admin`, upload the file under Backups and restore it. After that all old users and passwords apply again. Give the new PC the old one's IP address, and the phones find the PBX without any further change.
