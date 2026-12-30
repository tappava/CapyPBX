# Telefone (automatische Einrichtung)

Die Anlage richtet Yealink-Telefone selbst ein (Provisionierung). Du weist einem Telefon nur noch eine Nebenstelle zu. Konto, Passwort, Codecs, Tasten, Telefonbuch, Sprache, Uhrzeit, Nachrichtentaste und Firmware kommen automatisch. Eigene Einstellungen kannst du für alle Telefone, pro Modell, per Vorlage oder pro Gerät ergänzen.

![Die Seite Telefone](img/de-phones.webp "Alle Telefone mit Modell, MAC-Adresse, Nebenstelle und Vorlage. Rechts die Adresse für die automatische Einrichtung.")

<!-- keywords: Provisionierung, Auto Provisioning, Yealink, T46U, T54W, T33G, T31P, einrichten, Konfiguration, MAC, DHCP Option 66, Plug and Play, PnP -->

## Wie ein Telefon die Anlage findet {#finden}

Wähle einen der drei Wege:

1. **Plug and Play (im selben Netz):** Ein Telefon im Werkszustand fragt beim Start im Netzwerk nach einer Anlage (SIP-Multicast an 224.0.1.75) und bekommt die Antwort automatisch. Du musst nichts tun. Abschaltbar unter **Einstellungen** auf dieser Seite.
2. **DHCP-Option 66:** Trage die **Provisionierungs-Adresse** von rechts im Router als Option 66 ein. Dann richtet sich jedes neue Telefon im Netz selbst ein, auch in anderen Netzsegmenten.
3. **Von Hand:** Auf der Weboberfläche des Telefons unter *Einstellungen → Auto Provision → Server URL* die Adresse eintragen, dann „Autoprovision Now“.

Die Adresse hat die Form `http://<anlage>:8080/prov/<geheimer-teil>/`. **Kopieren** legt sie in die Zwischenablage.

> [!TIP]
> Telefon auf Werkseinstellungen zurücksetzen: bei den meisten Yealink-Modellen die OK-Taste etwa 10 Sekunden gedrückt halten, oder im Menü *Erweitert → Zurücksetzen*.

## Telefon zuweisen {#zuweisen}

Ein Telefon, das sich gemeldet hat, steht in der Liste als **Nicht zugewiesen**.

1. Klicke auf **Bearbeiten**.
2. Wähle die **Nebenstelle**, optional eine **Vorlage** und eine **Bezeichnung** (zum Beispiel „Empfang“).
3. **Speichern.** Spätestens nach zwei Minuten holt sich das Telefon die Konfiguration und meldet sich an.

![Telefon bearbeiten](img/de-phone-dialog.webp "Nebenstelle, Vorlage und Bezeichnung eines Telefons.")

**Telefon hinzufügen** legt ein Telefon vorab an, bevor es zum ersten Mal am Netz ist: mit **MAC-Adresse** (steht auf dem Aufkleber unter dem Telefon, 12 Zeichen) und **Modell**.

## Die Liste {#liste}

| Spalte | Bedeutung |
|---|---|
| **Telefon** | Modell, Bezeichnung, MAC-Adresse und Firmware-Version. |
| **Nebenstelle** | Die zugewiesene Nebenstelle oder **Nicht zugewiesen**. |
| **Vorlage** | Die zugewiesene [Vorlage](#vorlagen). |
| **Zuletzt** | Wann das Telefon zuletzt seine **Konfiguration** geholt hat und wann es sich zuletzt **angemeldet** hat. |

Die Knöpfe je Telefon:

- **Konfiguration:** eigene Einstellungen nur für dieses Telefon, siehe [Eigene Einstellungen](#editor).
- **Bearbeiten:** Nebenstelle, Vorlage, Bezeichnung ändern oder das Telefon entfernen. Ein entferntes Telefon bekommt beim nächsten Abruf keine Zugangsdaten mehr.
- **⟳ Konfiguration neu laden:** Das Telefon holt sich sofort die aktuelle Konfiguration (per SIP „check-sync“). Nur bei angemeldeten Telefonen.
- **⏻ Neu starten:** Startet das Telefon neu. Laufende Gespräche werden getrennt.

## Was automatisch eingerichtet wird {#automatisch}

- SIP-Konto mit Nummer, Name und Passwort, Server, Port und Transport
- Codecs in der Reihenfolge der Nebenstelle
- [Tasten](linekeys) mit Leuchttasten, Kurzwahlen und eigener Leitung
- Nachrichtentaste und -lampe für den [Anrufbeantworter](voicemail) (`*97`)
- das [Telefonbuch](phonebook) der Anlage unter *Verzeichnis → CapyPBX*
- Sprache des Telefonmenüs (nach der Sprache der Nebenstelle), Zeitzone, Zeitserver
- Heranholen-Codes für Leuchttasten
- ein zufälliges Admin-Passwort für die Weboberfläche des Telefons
- Firmware, wenn du eine hochgeladen hast

Änderungen an Nebenstellen, Tasten oder Vorlagen schickt die Anlage den Telefonen sofort.

## Eigene Einstellungen und Vorlagen {#editor}
<!-- keywords: Konfigurationseditor, Vorlage, Template, cfg, Yealink Parameter, Schlüssel Wert, Hintergrundbild, Klingelton, Sprache Telefon -->

Für alles, was die Anlage nicht von sich aus einstellt, gibt es eigene Einstellungen im Yealink-Format, eine pro Zeile:

```
# Kommentar
lang.gui = German
phone_setting.backlight_time = 60
features.dnd.enable = 1
```

Es gibt fünf Ebenen. Spätere überschreiben frühere:

1. **Alle Modelle** (Tabelle *Modelle und Firmware*, Zeile „Alle Modelle“)
2. **Modell**, zum Beispiel alle T46U
3. **Vorlage der Nebenstelle**, sie folgt der Person auf jedes Telefon
4. **Vorlage des Telefons**, zum Beispiel „Empfangstelefone“ für ein bestimmtes Gerät
5. **das einzelne Telefon** (Knopf **Konfiguration** in der Telefonliste)

![Weitere Einstellungen einer Vorlage mit Vorschau](img/de-phone-config.webp "Links die eigenen Zeilen, rechts live die fertige Datei, die das Telefon lädt. Deine Zeilen sind hervorgehoben.")

Der Editor zeigt rechts eine **Vorschau der Datei** genau so, wie das gewählte Telefon sie herunterlädt, mit allen Ebenen zusammengesetzt. Deine Zeilen sind farbig hervorgehoben. So siehst du sofort, ob eine spätere Ebene deine Einstellung überschreibt.

### Vorlagen {#vorlagen}
<!-- keywords: Vorlage, Tastenbelegung Vorlage, Tastenlayout, Vorlage Nebenstelle zuweisen, neues Telefon, Telefon tauschen -->

Eine Vorlage ist ein benannter Satz aus **Tasten** und **eigenen Einstellungen**, den du beliebig vielen Nebenstellen und Telefonen zuweist, zum Beispiel „Empfangstelefone“ mit Leuchttasten für alle Kollegen, Mailbox-Taste und großer Schrift.

**Neue Vorlage** öffnet den Editor mit Name, Beschreibung und zwei Reitern:

- **Tasten:** Die Tasten des Telefons als Bild, wie sie neben dem Display liegen. Unter **Tasten wie bei** wählst du das Modell, nach dem die Tasten gezeichnet werden (zum Beispiel T46U mit 27 Tasten auf drei Seiten). Klicke auf eine Taste und wähle Art, Ziel und Beschriftung; Ziehen tauscht zwei Tasten. Die Tastentypen erklärt [Tasten & Besetztlampen](linekeys#typen).
- **Weitere Einstellungen:** Eigene Zeilen im Yealink-Format wie oben, für alles andere.

![Tasten einer Vorlage](img/de-phone-template-keys.webp "Links die Tasten wie am Telefon, darunter die gewählte Taste. Rechts die Vorschau mit den Zeilen dieser Taste.")

Rechts zeigt die Vorschau sofort, was das gewählte Telefon lädt. Die Zeilen der Tasten, die du belegst, sind hervorgehoben, und die Vorschau springt zur gerade gewählten Taste.

**Zuweisen** (aufklappbar unter der Beschreibung):

- **Zugewiesene Nebenstellen:** Die Vorlage gilt für jedes Telefon dieser Person. Bekommt jemand ein neues Telefon und du weist es seiner Nebenstelle zu, lädt es automatisch dieselben Tasten und Einstellungen. Das ist meist die beste Wahl.
- **Zugewiesene Telefone:** Die Vorlage gilt für ein bestimmtes Gerät, egal wer daran angemeldet ist, zum Beispiel das Telefon im Besprechungsraum.

Die Vorlage einer Nebenstelle wählst du auch im Tasten-Dialog der Person, die eines Telefons im Dialog des Telefons. Hat ein Telefon beide, gewinnt bei gleicher Einstellung die Vorlage des Telefons. Die **eigenen Tasten** einer Nebenstelle überschreiben die Tasten der Vorlagen, Taste für Taste (siehe [Tasten aus der Vorlage](linekeys#vorlage)).

- **Kopieren** erstellt eine Kopie einer Vorlage mit Tasten (oder der Einstellungen eines Modells), die du dann abwandelst.
- **Löschen:** Die Telefone und Nebenstellen laufen ohne die Vorlage weiter.

## Modelle und Firmware {#firmware}
<!-- keywords: Firmware, Update Telefon, rom, Version -->

Die Tabelle **Modelle und Firmware** listet alle Modelle mit Anzahl der Telefone, Anzahl eigener Zeilen und Firmware.

- **Hochladen** nimmt die Firmware-Datei (`.rom`) für ein Modell. Die Version liest die Anlage aus dem Dateinamen. Telefone dieses Modells aktualisieren sich beim nächsten Abruf.
- ✕ entfernt die Firmware wieder.

Firmware gibt es auf der Support-Seite von Yealink für dein Modell.

## Einstellungen der Provisionierung {#einstellungen}

**Einstellungen** oben rechts öffnet die Optionen für alle Telefone:

| Feld | Bedeutung |
|---|---|
| **Adresse der Anlage für die Telefone** | Unter welcher Adresse sich die Telefone anmelden. Leer = die Adresse, über die das Telefon seine Konfiguration geholt hat (passt fast immer). |
| **Transport** | UDP, TCP oder TLS für die Anmeldung der Telefone. |
| **Ländervorwahl** | Zum Beispiel `49`. |
| **Amtsholung** | Wird externen Nummern aus dem Telefonbuch vorangestellt, meist `0`. |
| **Zeitserver** | NTP-Server für die Uhrzeit, zum Beispiel `pool.ntp.org` oder dein Router. |
| **Zeitzone (Abstand)** und **Zeitzone (Name)** | Zum Beispiel `+1` und `Germany(Berlin)`. |
| **Konfiguration nur im lokalen Netz ausliefern** | Empfohlen. Geräte aus dem Internet bekommen keine Konfiguration. |
| **Neue Telefone im Netz automatisch finden (Plug and Play)** | Schaltet Plug and Play an oder aus. |

**Neue Adresse erzeugen** vergibt einen neuen geheimen Teil der Provisionierungs-Adresse. Sinnvoll, wenn die alte nach außen gelangt ist. Danach müssen alle Telefone neu auf die Adresse eingestellt werden (DHCP-Option 66 anpassen).

> [!WARNING]
> Die Konfigurationsdateien enthalten die SIP-Passwörter. Deshalb ist die Adresse geheim, wer sie errät, wird nach mehreren Fehlversuchen gesperrt, und mit „nur im lokalen Netz“ kommt von außen niemand heran.

## Admin-Passwort der Telefone {#admin}

Rechts steht das **Admin-Passwort der Telefone**. Damit meldest du dich als Benutzer `admin` an der Weboberfläche eines eingerichteten Telefons an (im Browser die IP-Adresse des Telefons öffnen). **Anzeigen** macht es sichtbar.

## Andere Telefone {#andere}

Telefone anderer Hersteller, Softphones und DECT-Basisstationen funktionieren auch. Sie werden nur nicht automatisch eingerichtet. Trage die [SIP-Zugangsdaten](extensions#von-hand) von Hand ein.
