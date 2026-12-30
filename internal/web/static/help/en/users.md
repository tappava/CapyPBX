# Users and roles

Users are the logins for the web interface. They have nothing to do with extensions: an employee with a phone doesn't need a user, and a user doesn't need an extension. You manage users under **Settings → Users**.

![Settings, Users tab](img/en-settings-users.webp "All users with role, language and last sign-in. Your own is marked “you”.")

<!-- keywords: login, sign in, account, rights, role, administrator, operator, viewer, change password, access -->

## The three roles {#rollen}
<!-- keywords: permission, rights, admin, operator, viewer, read only -->

| Role | May |
|---|---|
| **Administrator** | Everything: extensions, routing, phones, settings, users, backups. Only administrators see the Logs and Settings pages. |
| **Operator** | See everything and control calls: end active calls, log queue agents in and out or pause them, listen to voicemail messages, mark them as read and delete them. An operator cannot change the setup. |
| **Viewer** | See everything, change nothing, no listening to messages. Good for a wall display with the overview. |

Buttons a role may not use are hidden or report an error.

## Create a user {#anlegen}

1. **New user**.
2. **User name:** 2 to 64 characters; letters, digits and `. _ @ -` are allowed. It cannot be changed later.
3. **Display name:** for example the full name. Optional.
4. Choose the **Role**.
5. **Password:** at least 10 characters.
6. **Save** and tell your colleague the user name and password.

Every user sets the interface language themselves at the bottom of the sidebar (see [Using the interface](interface#seitenleiste)). New users start with the default language from [Settings](settings#allgemein).

## Edit a user and change the password {#bearbeiten}
<!-- keywords: forgot password, reset password, new password -->

**Edit** opens the user. Display name and role can be changed. Under **New password** you set a new password. Leaving it empty keeps the old one.

When the password is changed, all of that user's sessions are ended. They must sign in again everywhere. This is also how you lock out someone whose password has become known.

> [!NOTE]
> Operators and viewers cannot change their own password. An administrator does it for them. Administrators change their own password the same way: edit themselves, **New password**, save.

## Delete a user {#loeschen}

**Delete** removes the user at once. Two things are not possible:

- You cannot delete yourself.
- The last administrator can neither be deleted nor given another role. At least one administrator must always remain.

## The first administrator {#admin}
<!-- keywords: admin, first password, ADMIN-PASSWORD.txt -->

On the very first start the PBX creates the user `admin` with a random password. It is shown in the console window and stored in the file `data\ADMIN-PASSWORD.txt`. Change it after the first sign-in and delete the file. See [First steps](firststeps).

> [!TIP]
> Create a second administrator and keep their password in a safe place. A forgotten password can only be reset by another administrator.

## Sessions and security {#sitzung}
<!-- keywords: session, signed out, 12 hours, cookie -->

- A sign-in is valid for 12 hours, then the sign-in page appears again.
- After 5 wrong passwords within 10 minutes the IP address is banned. See [Security](security).
- Sign-ins and changes are recorded in the audit log with user and time.
- For programs instead of people there are [API keys](api). Never give a program a user's password.
