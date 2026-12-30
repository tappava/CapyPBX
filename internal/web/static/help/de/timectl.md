# Zeitsteuerung

Mit der Zeitsteuerung gehen Anrufe je nach Uhrzeit, Wochentag, Feiertag oder Zeitraum woandershin. Typisch: Nach Feierabend und an Feiertagen geht die Hauptnummer auf den Anrufbeantworter, im Betriebsurlaub auf das Bereitschaftshandy, und die Gruppe „Vertrieb“ klingelt nur zu den Bürozeiten.

![Zeitsteuerung](img/de-timectl.webp "Links die Regeln und die Feiertage einer Region, rechts die Zeitpläne mit ihrem aktuellen Zustand.")

<!-- keywords: Öffnungszeiten, Bürozeiten, Feierabend, Nachtschaltung, Tag/Nacht, Feiertage, Betriebsurlaub, Urlaub, Wochenende, Zeitplan, Kalender -->

Die Zeitsteuerung besteht aus zwei Teilen:

1. **Zeitpläne** beschreiben, wann „geöffnet“ ist.
2. **Regeln** sagen, wohin Anrufe gehen, solange ein Zeitplan geschlossen (oder geöffnet) ist.

## Zeitpläne {#zeitplaene}
<!-- keywords: Zeitplan, Öffnungszeit, Wochentage, Uhrzeit, Schließtage, Zeitzone -->

Rechts auf der Seite stehen die Zeitpläne mit ihrem Zustand gerade jetzt (**geöffnet** oder **geschlossen**). **Hinzufügen** legt einen neuen an.

![Zeitplan bearbeiten](img/de-schedule-dialog.webp "Öffnungszeiten, Feiertage eines Bundeslands und eigene Schließtage.")

| Feld | Bedeutung |
|---|---|
| **Name** | Zum Beispiel „Bürozeiten“. |
| **Zeitzone** | Zum Beispiel `Europe/Berlin`. Sommer- und Winterzeit werden automatisch berücksichtigt. |
| **Öffnungszeiten** | Wochentage und Uhrzeiten, siehe unten. |
| **Gesetzliche Feiertage** | Eine Region: Deutschland bundesweit, eines der 16 Bundesländer, Österreich oder die Schweiz. An diesen Feiertagen ist geschlossen. |
| **Schließtage** | Eigene geschlossene Tage und Zeiträume, siehe unten. |

### Öffnungszeiten schreiben {#oeffnungszeiten}

Tage als Zahlen: `1` = Montag … `6` = Samstag, `0` = Sonntag. Ein Bereich mit Bindestrich, dahinter die Uhrzeit von–bis. Mehrere Angaben trennst du mit `;`.

| Eingabe | Bedeutung |
|---|---|
| `1-5 08:00-17:00` | Montag bis Freitag 8 bis 17 Uhr |
| `1-4 08:00-17:00; 5 08:00-13:00` | Mo–Do bis 17 Uhr, Freitag bis 13 Uhr |
| `1-5 08:00-12:00; 1-5 13:00-17:00` | mit Mittagspause |
| `6 09:00-12:00` | Samstagvormittag |
| `0-6 00:00-23:59` | immer geöffnet (sinnvoll für reine Urlaubs-Zeitpläne) |

Versteht die Anlage eine Angabe nicht, sagt sie, welche, mit einem Beispiel. Ohne Öffnungszeiten ist ein Zeitplan nie geöffnet.

### Schließtage schreiben {#schliesstage}
<!-- keywords: Brückentag, Weihnachten, Silvester, Betriebsferien, Inventur -->

| Eingabe | Bedeutung |
|---|---|
| `12-24` | jedes Jahr am 24. Dezember |
| `2026-04-03` | einmalig an diesem Tag |
| `12-24..01-01` | jedes Jahr vom 24. Dezember bis 1. Januar (über den Jahreswechsel) |
| `2026-08-03..2026-08-21` | einmalig in diesem Zeitraum, zum Beispiel Betriebsurlaub |

Mehrere Angaben trennst du mit Komma, Semikolon oder Leerzeichen. Schließtage gelten zusätzlich zu den gesetzlichen Feiertagen.

### Feiertage nachsehen {#feiertage}

Unter den Regeln zeigt die Karte **Gesetzliche Feiertage** alle Feiertage einer Region und eines Jahres mit Datum. Die Anlage berechnet sie selbst, auch bewegliche Feiertage wie Ostern, Pfingsten oder Fronleichnam und regionale wie den Buß- und Bettag in Sachsen.

## Regeln {#regeln}
<!-- keywords: Regel, Umleitung, Nachtschaltung, umleiten, Zeitregel -->

**Neue Regel** öffnet den Dialog:

![Zeitregel bearbeiten](img/de-timerule-dialog.webp "Eine Regel gilt für eine Route, Gruppe oder Kette und leitet um, solange ihr Zeitplan geschlossen ist.")

| Feld | Bedeutung |
|---|---|
| **Gilt für** | Eine eingehende Route, eine Gruppe oder eine Anrufkette. |
| **Zeitplan** | Welcher Zeitplan entscheidet. |
| **Umleiten, wenn** | „der Zeitplan geschlossen ist“ (typisch) oder „der Zeitplan offen ist“ (zum Beispiel für einen Urlaubs-Zeitplan, der nur im Urlaub „offen“ ist). |
| **Umleiten an** | Nebenstelle, Gruppe, Kette, Warteschlange, Sprachmenü, Anrufbeantworter oder externe Nummer. |
| **Reihenfolge** | Haben mehrere Regeln dasselbe Ziel, wird die mit der kleineren Zahl zuerst geprüft. |
| **Notiz** | Zum Beispiel „Betriebsurlaub“. |
| **Aktiv** | Aus: Die Regel wird ignoriert. |

Die Liste zeigt bei jeder Regel, ob sie **gerade aktiv** ist (leitet jetzt um), **wartet** oder deaktiviert ist.

### So wird entschieden {#ablauf}

1. Ein Anruf kommt bei einer eingehenden Route, Gruppe oder Kette an.
2. Die Anlage prüft deren Regeln in der eingestellten Reihenfolge.
3. Die **erste passende Regel gewinnt**: Der Anruf geht an ihr Ziel.
4. Passt keine Regel, läuft alles wie sonst.

Eine Regel kann nicht auf das umleiten, zu dem sie selbst gehört.

## Zeitplan direkt an der eingehenden Route {#route}

Für den einfachsten Fall brauchst du keine Regel: Jede [eingehende Route](routing#eingehend) hat selbst die Felder **Zeitplan** und **Außerhalb der Zeiten**. Regeln sind dann nützlich, wenn du mehrere Fälle unterscheiden willst (Feierabend, Betriebsurlaub, Notdienst) oder Gruppen und Ketten steuern willst.

## Beispiele {#beispiele}

**Feierabend und Feiertage auf den Anrufbeantworter:**

1. Zeitplan „Bürozeiten“: `1-4 08:00-17:00; 5 08:00-13:00`, Feiertage Bayern, Schließtage `12-24..01-01`.
2. Regel: Gilt für „Eingehende Route: Zentrale“, Zeitplan „Bürozeiten“, umleiten, wenn geschlossen, an „Anrufbeantworter Zentrale“.

**Betriebsurlaub aufs Handy:**

1. Zeitplan „Betriebsurlaub“: Öffnungszeiten `0-6 00:00-23:59`, Schließtage `2026-08-03..2026-08-21`.
2. Regel: Gilt für die Route „Zentrale“, Zeitplan „Betriebsurlaub“, umleiten, wenn geschlossen, an die externe Nummer `00170 1234567`, Reihenfolge 1 (vor der Feierabend-Regel).

**Vertrieb nur zu Bürozeiten:**

Regel: Gilt für „Gruppe: Vertrieb“, Zeitplan „Bürozeiten“, umleiten, wenn geschlossen, an die Warteschlange „Support“ oder den Anrufbeantworter.

> [!RUFUS]
> Prüfe neue Regeln einmal mit einem Anruf vom Handy. In der Liste siehst du sofort, welche Regel gerade aktiv ist.
