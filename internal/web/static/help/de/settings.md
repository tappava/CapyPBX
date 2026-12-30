# Einstellungen: System und Zertifikat

Unter **Einstellungen** liegen die Grundeinstellungen der Anlage, aufgeteilt in Reiter: **System**, **Benutzer**, **API-Schlüssel**, **KI-Agenten**, **Codes**, **Aufzeichnung**, **Zertifikat** und **Sicherungen**. Dieses Kapitel beschreibt System, Codes und Zertifikat. Die anderen Reiter haben eigene Kapitel: [Benutzer](users), [API-Schlüssel](api), [KI-Agenten](agents), [Gesprächsaufzeichnung](recording) und [Sicherungen](backups).

Die Einstellungen sehen und ändern nur Administratoren.

![Einstellungen, Reiter System](img/de-settings-system.webp "Netzwerk und Ports, Allgemeines und rechts die Update-Prüfung.")

<!-- keywords: Konfiguration, Setup, System, Optionen, capypbx.json -->

## Netzwerk und Ports {#netzwerk}
<!-- keywords: Port ändern, 8080, 5060, 5061, RTP, NAT, öffentliche IP, externe IP, Adresse, listen -->

| Feld | Bedeutung | Vorgabe |
|---|---|---|
| **Weboberfläche und API** | Adresse und Port der Weboberfläche. Auch die Telefone holen hier ihre Konfiguration. | `:8080` |
| **SIP (UDP und TCP)** | Port, an dem Telefone und Provider die Anlage erreichen. | `:5060` |
| **SIP über TLS** | Verschlüsselter SIP-Port. Leer = aus. | `:5061` |
| **RTP-Ports von / bis** | Bereich für die Sprache. Jede Sprachverbindung braucht zwei Ports. 1000 Ports reichen für mehrere hundert gleichzeitige Gespräche. | 10000 bis 10999 |
| **Öffentliche IP-Adresse** | Nur nötig, wenn Telefone oder der Provider die Anlage über das Internet erreichen und die Anlage hinter einem Router steht (NAT). „automatisch“ lässt das Feld leer. | leer |

Die Form ist immer `Adresse:Port`. `:8080` heißt: alle Netzwerkkarten, Port 8080. Mit `192.168.1.10:8080` hört die Anlage nur auf dieser einen Adresse.

> [!WARNING]
> Nach dem Ändern von Ports müssen Firewall und Router dazu passen. Wenn du den Port der Weboberfläche änderst, erreichst du sie nach dem Neustart nur noch unter dem neuen Port. Telefone, die ihre Konfiguration über den alten Port holen, musst du neu auf die Anlage zeigen lassen (siehe [Telefone](phones#finden)). Die Liste aller Ports steht unter [Installation → Firewall](installation#firewall).

## Allgemein {#allgemein}
<!-- keywords: Sprache, Standardsprache, Protokoll aufbewahren, Konsole -->

| Feld | Bedeutung |
|---|---|
| **Standardsprache** | Sprache der Anmeldeseite, neuer Benutzer und der Ansagen für externe Anrufer. Jeder Benutzer kann sich die Oberfläche trotzdem in seiner Sprache einstellen. |
| **Protokolle aufbewahren (Tage)** | So lange bleiben die Protokolldateien in `data\logs`. Vorgabe: 30 Tage. |
| **Protokoll auch im Konsolenfenster anzeigen** | Schreibt alles zusätzlich in das schwarze Fenster, in dem die Anlage läuft. |

## Speichern und neu starten {#neustart}
<!-- keywords: Neustart, restart, neu starten, gilt nach Neustart -->

**Speichern** schreibt die Einstellungen in die Datei `data\capypbx.json`. Ports und Adressen gelten erst nach einem Neustart. Die Seite zeigt dann den Hinweis „Gespeicherte Änderungen gelten erst nach einem Neustart“ mit einem Knopf dafür.

**Neu starten** startet die Anlage im selben Fenster neu. Das dauert wenige Sekunden. Laufende Gespräche werden getrennt, Telefone melden sich danach von selbst wieder an. Die Seite lädt sich neu, sobald die Anlage wieder da ist.

## Updates {#updates}
<!-- keywords: Update, Aktualisierung, neue Version, GitHub, Version prüfen -->

Rechts auf dem Reiter System steht die Update-Prüfung. Ist **Einmal am Tag nach neuen Versionen suchen** an, fragt die Anlage bei GitHub nach, ob es eine neuere Version gibt. Es wird nichts heruntergeladen oder installiert, nur die Versionsnummer abgefragt. Gibt es eine neue Version, erscheint ein Hinweis hier und auf der [Übersicht](dashboard#update).

**Jetzt prüfen** fragt sofort nach. Wie du dann aktualisierst, steht unter [Installation → Update](installation#update).

## Codes {#codes}
<!-- keywords: Kennziffern, Tastencodes, Sterncodes, Feature Codes, ändern, abschalten, *21, *76 -->

Der Reiter **Codes** listet alle Tastencodes der Anlage: Umleitung, Nicht stören, Rufnummer unterdrücken, Anrufer sperren, Anrufbeantworter, Warteschlangen, Heranholen, Kurzwahl und den Code für die Aufzeichnung im Gespräch. Jede Zeile hat:

- **Code:** frei wählbar, beginnt mit `*` oder `#`, dann bis zu fünf Ziffern, `*` oder `#`.
- **Aktiv:** abgeschaltete Codes tun nichts mehr.
- **Standard:** der ursprüngliche Code. Der Zusatz zeigt, ob eine Nummer folgt, zum Beispiel „+ Ziel (optional)“ bei Umleitungen.

Kein aktiver Code darf der Anfang eines anderen sein (`*7` und `*76` gleichzeitig geht nicht), sonst lehnt die Anlage das Speichern ab und nennt beide Codes. Der Code für die Aufzeichnung im Gespräch zählt dabei nicht mit, denn er wird während eines Gesprächs getippt, nicht gewählt.

Nach dem Speichern gelten die Codes sofort. Automatisch eingerichtete [Telefone](phones) bekommen bei der nächsten Abfrage passende Tasten (Nicht stören, Umleitung, Heranholen, Mailbox). **Standard wiederherstellen** stellt alle Codes zurück. Eine Übersicht zum Ausdrucken steht unter [Am Telefon](phone-usage#codes).

## Zertifikat für SIP über TLS {#certificate}
<!-- keywords: TLS, SSL, Zertifikat, PEM, Let's Encrypt, verschlüsselt, SIPS, Port 5061, selbst signiert -->

![Reiter Zertifikat](img/de-settings-certificate.webp "Das aktuelle Zertifikat und das Feld für ein eigenes.")

Mit TLS sind Anmeldedaten und Rufnummern auf dem Weg zwischen Telefon und Anlage verschlüsselt. Beim ersten Start erzeugt die Anlage selbst ein Zertifikat (**Selbst signiert**). Das reicht im eigenen Netz. Telefone im Internet brauchen ein Zertifikat, das für den Namen der Anlage ausgestellt ist, zum Beispiel `pbx.firma.de`.

Oben steht das aktuelle Zertifikat mit **Inhaber**, **Aussteller**, **Gültig für** (Namen), **Gültig bis** und den verbleibenden Tagen.

So installierst du ein eigenes Zertifikat:

1. Füge unter **Zertifikat (PEM)** das Zertifikat ein, gefolgt von den Zwischenzertifikaten. Der Text beginnt mit `-----BEGIN CERTIFICATE-----`.
2. Füge unter **Privater Schlüssel (PEM)** den passenden Schlüssel ein (`-----BEGIN PRIVATE KEY-----` oder `-----BEGIN RSA PRIVATE KEY-----`).
3. **Installieren.** Die Anlage prüft, ob beides zusammenpasst. Das Zertifikat gilt nach einem [Neustart](#neustart).

**Zurück zum selbst erzeugten** entfernt das eigene Zertifikat wieder.

> [!TIP]
> Das Zertifikat läuft ab. Trage dir das Datum „Gültig bis“ in den Kalender ein, damit du rechtzeitig ein neues installierst. Zertifikat und Schlüssel sind in jeder [Sicherung](backups) enthalten.

Damit ein Telefon TLS benutzt, muss es auf Port 5061 mit Transport TLS eingestellt sein. Wie man ein Telefon von Hand einrichtet, steht unter [Nebenstellen](extensions#von-hand).
