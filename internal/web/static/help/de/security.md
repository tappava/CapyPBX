# Sicherheit & Sperren

Eine Telefonanlage im Netz wird angegriffen. Im Internet probieren Programme rund um die Uhr Passwörter für SIP-Konten durch, um auf fremde Kosten zu telefonieren. Die Anlage hat deshalb einen eingebauten Schutz (wie das bekannte Programm Fail2ban): Wer zu oft ein falsches Passwort eingibt, wird für eine Weile gesperrt.

![Die Seite Sicherheit](img/de-security.webp "Gesperrte Adressen oben, darunter die Regeln und die Ausnahmeliste.")

<!-- keywords: Fail2ban, Sperre, gesperrt, IP gesperrt, Bann, Ban, Angriff, Hacker, Brute Force, Passwort raten, Blockieren, Blacklist, Whitelist -->

## So funktioniert der Schutz {#funktion}

Jeder Bereich der Anlage meldet Fehlversuche:

| Bereich | Was als Fehlversuch zählt |
|---|---|
| **SIP/Telefone** | Falsches SIP-Passwort, Anmeldung für eine fremde Nummer, kaputte Anmeldedaten, Anruf mit der Absendernummer einer anderen Nebenstelle |
| **Weboberfläche** | Falsches Passwort bei der Anmeldung oder beim Ändern des eigenen Passworts, falscher Teil in der Provisionierungs-Adresse |
| **API** | Ungültiger API-Schlüssel |
| **Mailbox-PIN** | Falsche PIN beim Abhören des Anrufbeantworters per Telefon |

Kommen von einer IP-Adresse innerhalb des Zeitfensters zu viele Fehlversuche, wird sie gesperrt, und zwar **für alle Bereiche**. Eine gesperrte Adresse bekommt keine Antwort mehr, weder vom Telefon-Teil noch von der Weboberfläche.

Jede weitere Sperre derselben Adresse dauert doppelt so lang wie die vorige, bis zur Höchstdauer. Wer es immer wieder versucht, ist also schnell tagelang draußen.

> [!NOTE]
> Der Rechner der Anlage selbst (127.0.0.1 bzw. ::1) wird nie gesperrt. Wenn du dich ausgesperrt hast, kannst du dich direkt am PC der Anlage unter `http://localhost:8080` anmelden und die Sperre aufheben.

## Die Regeln {#regeln}
<!-- keywords: Versuche, Zeitfenster, Sperrdauer, Grenzwert -->

Die Tabelle **Regeln** zeigt pro Bereich, wann gesperrt wird. Voreingestellt ist:

| Bereich | Versuche | Zeitfenster | Erste Sperre | Höchstens |
|---|---|---|---|---|
| SIP/Telefone | 5 | 10 Minuten | 15 Minuten | 7 Tage |
| Weboberfläche | 5 | 10 Minuten | 15 Minuten | 7 Tage |
| API | 10 | 10 Minuten | 15 Minuten | 7 Tage |
| Mailbox-PIN | 3 | 10 Minuten | 30 Minuten | 7 Tage |

Beispiel: Ein Telefon mit falsch eingetipptem Passwort versucht sich fünfmal anzumelden und wird 15 Minuten gesperrt. Passiert es danach wieder, sind es 30 Minuten, dann 60 und so weiter.

## Gesperrte Adressen {#sperren}
<!-- keywords: entsperren, freigeben, aufheben, dauerhaft -->

Die Liste zeigt jede gesperrte Adresse mit Bereich, Grund (etwa „wrong password for admin“), Anzahl der Versuche, der wievielten Sperre und dem Ende der Sperre.

- **Entsperren** hebt die Sperre sofort auf. Nimm das, wenn ein eigenes Telefon oder ein Kollege versehentlich gesperrt wurde, nachdem das Passwort korrigiert ist.
- **Dauerhaft sperren** macht aus einer zeitlichen eine unbegrenzte Sperre. Sinnvoll für Adressen, die eindeutig Angreifer sind.
- **Auch abgelaufene zeigen** blendet frühere, bereits beendete Sperren ein. So siehst du, wer es schon öfter versucht hat.

Sperren erscheinen live, ohne dass du die Seite neu laden musst. Die Zahl der aktuell gesperrten Adressen steht auch auf der [Übersicht](dashboard#kennzahlen).

## Eine Adresse von Hand sperren {#manuell}

**IP sperren** öffnet ein Fenster für eine IP-Adresse und einen Grund. Die Sperre gilt dauerhaft, bis du sie mit **Entsperren** aufhebst. Im Bereich steht dann „von Hand“.

## Ausnahmeliste {#ausnahmen}
<!-- keywords: Allowlist, Whitelist, Büro-LAN, nie sperren, vertrauenswürdig, CIDR -->

Netze auf der Ausnahmeliste werden nie gesperrt. Trage dort zum Beispiel das Büronetz ein, damit ein Telefon mit falschem Passwort nicht gleich die ganze Etage aussperrt, wenn alle über denselben Router ins Netz gehen.

1. Gib unter **Netz oder IP** eine einzelne Adresse (`192.168.1.20`) oder ein ganzes Netz in CIDR-Schreibweise (`192.168.1.0/24`) ein.
2. Optional eine **Notiz**, zum Beispiel „Büro-LAN“.
3. **Hinzufügen.**

> [!WARNING]
> Trage keine großen öffentlichen Netze ein. Was auf der Ausnahmeliste steht, kann beliebig oft Passwörter ausprobieren.

## Sperrliste für Anrufer {#sperrliste}
<!-- keywords: Sperrliste, Blacklist, blockieren, Werbeanrufe, Spam, Rufnummer sperren, unerwünschte Anrufer -->

Die Karte **Sperrliste** hält Anrufer von draußen fern. Ein Eintrag besteht aus:

- **Nummer:** eine Rufnummer wie `030 1234567` oder `+49 30 1234567` (die Anlage vergleicht beide Schreibweisen) oder ein Anfang mit `*`, zum Beispiel `+49900*` für alle 0900-Nummern.
- **Was passiert:** **Abweisen** (es klingelt nichts, der Anrufer hört „abgelehnt“), **Ansage, dann auflegen** („Dieser Anschluss nimmt Ihren Anruf nicht an“) oder **Weiter an** ein Ziel, zum Beispiel einen Anrufbeantworter.
- **Gesperrt bis** (optional): danach gilt der Eintrag nicht mehr.
- **Notiz.**

Die Spalte **Abgewiesen** zählt, wie oft ein Eintrag zugeschlagen hat. **Importieren** nimmt viele Nummern auf einmal auf, eine pro Zeile, optional mit Notiz nach `;` oder als CSV-Datei. Schneller geht es aus der Anrufliste: Auf der Seite [Nebenstellen](extensions#details) hat jeder eingehende Anruf eine Taste ⊘. Am Telefon sperrt `*30` den letzten externen Anrufer (siehe [Am Telefon](phone-usage#sperren)).

Kontakte, die im [Telefonbuch](phonebook) als VIP markiert sind, kommen immer durch.

## Anonyme Anrufer {#anonym}
<!-- keywords: anonym, unterdrückte Nummer, ohne Nummer, unbekannt, CLIR -->

Die Karte **Anrufer ohne Rufnummer** legt fest, was mit anonymen Anrufen passiert: **Durchstellen wie gewohnt** (Standard), **Abweisen**, **Ansage: bitte mit Rufnummer anrufen** oder weiter an ein Ziel. Mit **Nur wenn dieser Zeitplan geschlossen ist** gilt die Regel zum Beispiel nur außerhalb der Geschäftszeiten (siehe [Zeitsteuerung](timectl)).

## Weitere Tipps {#tipps}
<!-- keywords: sicher, Passwort, Port, Router, Telefonbetrug, Toll Fraud -->

- Lass die Anlage die SIP-Passwörter erzeugen. Sie sind lang und zufällig. Siehe [Nebenstellen](extensions#passwort).
- Gib den Nebenstellen nur die [Wählrechte](extensions#berechtigungen), die sie brauchen. Ausland und Sondernummern sind die teuren Ziele bei Telefonbetrug.
- Leite im Router nur die Ports weiter, die du wirklich brauchst. Für Telefone nur im eigenen Netz muss gar nichts weitergeleitet werden. Siehe [Installation](installation#firewall).
- Für Telefone außerhalb des Büros ist SIP über TLS (Port 5061) besser als unverschlüsseltes SIP. Siehe [Zertifikat](settings#certificate).
- Der Zugang für [KI-Agenten](agents#rechte) ist ab Werk aus und geht nur im lokalen Netzwerk. Gib einem Agenten nur die Stufe, die er braucht.
- Jede Änderung an der Anlage steht mit Benutzer und Zeitpunkt im Änderungsprotokoll, die letzten Einträge zeigt die [Übersicht](dashboard#aenderungen).
