# Erste Schritte

In diesem Kapitel richtest du die Anlage vom ersten Start bis zum ersten Gespräch nach draußen ein. Jeder Schritt verweist auf das Kapitel mit allen Details.

<!-- keywords: Schnellstart, Einrichtung, Anleitung, Einstieg, Inbetriebnahme, Checkliste -->

## 1. Programm starten {#starten}

1. Entpacke das ZIP-Paket in einen festen Ordner, zum Beispiel `D:\CapyPBX`.
2. Starte `capypbx.exe` mit einem Doppelklick. Ein Konsolenfenster zeigt die Adresse, und der Browser öffnet `http://localhost:8080`.
3. Windows fragt eventuell, ob das Programm ins Netzwerk darf. Erlaube den Zugriff für **private Netzwerke**.

Die Anlage läuft, solange das Fenster offen ist. Wie sie automatisch startet, steht unter [Installation & Betrieb](installation#autostart).

## 2. Anmelden und Passwort ändern {#anmelden}

Beim ersten Start legt die Anlage den Benutzer **admin** mit einem zufälligen Passwort an. Es steht im Konsolenfenster und in der Datei `data\ADMIN-PASSWORD.txt`.

![Die Anmeldeseite](img/de-login.webp "Die Anmeldeseite. Unten wählst du die Sprache der Oberfläche.")

1. Melde dich mit `admin` und diesem Passwort an.
2. Öffne **Einstellungen → Benutzer** und gib dem Administrator ein eigenes Passwort (mindestens 10 Zeichen). Siehe [Benutzer & Rollen](users).
3. Lösche danach die Datei `ADMIN-PASSWORD.txt`.

## 3. Netzwerk prüfen {#netzwerk}

- Gib dem PC eine **feste IP-Adresse**, am einfachsten als DHCP-Reservierung im Router. Sonst finden die Telefone die Anlage nach einem Neustart nicht mehr.
- Sollen Telefone von außerhalb (Homeoffice) oder ein Anbieter ohne Registrierung erreichbar sein, trage unter **Einstellungen → System** die öffentliche IP ein. Siehe [Einstellungen](settings#netzwerk).
- Welche Ports in der Firewall offen sein müssen, steht unter [Installation & Betrieb](installation#firewall).

## 4. Nebenstellen anlegen {#nebenstellen}

Lege unter **Nebenstellen → Neue Nebenstelle** für jede Person oder jedes Telefon eine Nummer an, zum Beispiel 101, 102, 103. Die Anlage erzeugt das SIP-Passwort selbst. Alle Felder erklärt [Nebenstellen](extensions).

## 5. Telefone anschließen {#telefone}

Yealink-Telefone richten sich selbst ein:

1. Setze das Telefon auf Werkseinstellungen zurück und stecke es ins Netzwerk. Im selben Netz findet es die Anlage von allein (Plug and Play).
2. Es erscheint unter **Telefone** als „Nicht zugewiesen“.
3. Klicke auf **Bearbeiten**, wähle die Nebenstelle und speichere. Innerhalb von zwei Minuten lädt das Telefon Konto, Tasten, Telefonbuch und Uhrzeit und meldet sich an.

Andere Wege (DHCP-Option 66, Adresse von Hand, Telefone anderer Hersteller) beschreibt [Telefone](phones).

## 6. Intern testen {#intern-testen}

Rufe von 101 die 102 an. Auf der Seite **Nebenstellen** wechselt der Status live von „Frei“ über „Klingelt“ zu „Im Gespräch“.

## 7. Telefonanbieter verbinden {#anbieter}

Lege unter **Trunks & Routing → Neuer Trunk** deinen SIP-Zugang an. Die Zugangsdaten findest du im Kundenportal des Anbieters. Nach dem Speichern sollte der Status auf **Registriert** (grün) springen. Siehe [Trunks](trunks).

## 8. Ausgehend und eingehend regeln {#routen}

1. **Ausgehende Route:** Präfix `0` → dein Trunk, „Vorwahl vor dem Weiterwählen entfernen“ an. Dann wählt man am Telefon `0` + Rufnummer.
2. **Eingehende Route:** Nummer `*` (alle anderen) → zum Beispiel die Gruppe „Empfang“, ein Sprachmenü oder eine Anrufkette.

Alles dazu steht unter [Routing](routing). Notrufe 110 und 112 funktionieren immer, auch ohne Präfix.

## 9. Komfort einrichten {#komfort}

Jetzt ist die Anlage betriebsbereit. Je nach Bedarf geht es weiter mit:

- [Gruppen](groups) und [Anrufketten](chains), damit Anrufe die richtigen Leute erreichen,
- [Anrufbeantworter](voicemail) mit E-Mail-Versand,
- [Sprachmenü](ivr) und [Warteschlange](queues) für die Hauptnummer,
- [Zeitsteuerung](timectl) für Feierabend, Feiertage und Betriebsurlaub,
- [Telefonbuch](phonebook) und [Tasten](linekeys) für die Telefone.

## 10. Datensicherung einschalten {#sicherung}

Öffne **Einstellungen → Sicherungen**, wähle ein Ziel (zum Beispiel eine Netzwerkfreigabe) und schalte die tägliche Sicherung ein. Siehe [Datensicherung](backups).

> [!WARNING]
> Ohne Sicherung gehen bei einem Festplattenschaden alle Einstellungen, Nachrichten und Ansagen verloren. Richte sie gleich am ersten Tag ein.
