# Benutzer und Rollen

Benutzer sind die Anmeldungen für die Weboberfläche. Sie haben nichts mit den Nebenstellen zu tun: Ein Mitarbeiter mit Telefon braucht keinen Benutzer, und ein Benutzer braucht keine Nebenstelle. Die Benutzer verwaltest du unter **Einstellungen → Benutzer**.

![Einstellungen, Reiter Benutzer](img/de-settings-users.webp "Alle Benutzer mit Rolle, Sprache und letzter Anmeldung. Dein eigener ist mit „du“ markiert.")

<!-- keywords: Login, Anmeldung, Konto, Account, Rechte, Rolle, Administrator, Bediener, Nur ansehen, Passwort ändern, Zugang -->

## Die drei Rollen {#rollen}
<!-- keywords: Berechtigung, Rechte, Admin, Operator, Viewer, Leserechte -->

| Rolle | Darf |
|---|---|
| **Administrator** | Alles: Nebenstellen, Routing, Telefone, Einstellungen, Benutzer, Sicherungen. Nur Administratoren sehen die Seiten Protokoll und Einstellungen. |
| **Bediener** | Alles sehen und Gespräche steuern: laufende Gespräche beenden, Agenten in Warteschlangen an- und abmelden oder pausieren, Nachrichten auf Anrufbeantwortern anhören, als gehört markieren und löschen. Ändern kann ein Bediener nichts an der Einrichtung. |
| **Nur ansehen** | Alles sehen, nichts ändern, keine Nachrichten anhören. Gut für eine Wandanzeige mit der Übersicht. |

Knöpfe, die eine Rolle nicht benutzen darf, sind ausgeblendet oder melden einen Fehler.

## Benutzer anlegen {#anlegen}

1. **Neuer Benutzer**.
2. **Benutzername:** 2 bis 64 Zeichen, erlaubt sind Buchstaben, Ziffern und `. _ @ -`. Er lässt sich später nicht mehr ändern.
3. **Anzeigename:** zum Beispiel der volle Name. Optional.
4. **Rolle** wählen.
5. **Passwort:** mindestens 10 Zeichen.
6. **Speichern** und dem Kollegen Benutzername und Passwort mitteilen.

Die Sprache der Oberfläche stellt jeder Benutzer selbst unten in der Seitenleiste ein (siehe [Bedienung](interface#seitenleiste)). Neue Benutzer starten mit der Standardsprache aus den [Einstellungen](settings#allgemein).

## Benutzer bearbeiten und Passwort ändern {#bearbeiten}
<!-- keywords: Passwort vergessen, Passwort zurücksetzen, neues Passwort -->

**Bearbeiten** öffnet den Benutzer. Anzeigename und Rolle lassen sich ändern. Unter **Neues Passwort** setzt du ein neues Passwort. Leer lassen behält das alte.

Wird das Passwort geändert, werden alle Sitzungen dieses Benutzers beendet. Er muss sich überall neu anmelden. So sperrst du auch jemanden aus, dessen Passwort bekannt geworden ist.

> [!NOTE]
> Bediener und „Nur ansehen“ können ihr Passwort nicht selbst ändern. Das macht ein Administrator für sie. Administratoren ändern ihr eigenes Passwort genauso: sich selbst bearbeiten, **Neues Passwort**, speichern.

## Benutzer löschen {#loeschen}

**Löschen** entfernt den Benutzer sofort. Zwei Dinge gehen nicht:

- Du kannst dich nicht selbst löschen.
- Der letzte Administrator kann weder gelöscht noch zu einer anderen Rolle gemacht werden. Es muss immer mindestens ein Administrator bleiben.

## Der erste Administrator {#admin}
<!-- keywords: admin, erstes Passwort, ADMIN-PASSWORD.txt -->

Beim allerersten Start legt die Anlage den Benutzer `admin` mit einem zufälligen Passwort an. Es steht im Konsolenfenster und in der Datei `data\ADMIN-PASSWORD.txt`. Ändere es nach der ersten Anmeldung und lösche die Datei. Siehe [Erste Schritte](firststeps).

> [!TIP]
> Lege einen zweiten Administrator an und bewahre dessen Passwort sicher auf. Ein vergessenes Passwort lässt sich nur von einem anderen Administrator neu setzen.

## Sitzungen und Sicherheit {#sitzung}
<!-- keywords: Sitzung, abgemeldet, 12 Stunden, Cookie -->

- Eine Anmeldung gilt 12 Stunden, danach erscheint wieder die Anmeldeseite.
- Nach 5 falschen Passwörtern in 10 Minuten wird die IP-Adresse gesperrt. Siehe [Sicherheit](security).
- Anmeldungen und Änderungen stehen im Änderungsprotokoll mit Benutzer und Zeit.
- Für Programme statt Menschen gibt es [API-Schlüssel](api). Gib einem Programm nie das Passwort eines Benutzers.
