# Protokoll

Das Protokoll zeigt, was die Anlage gerade tut: welche Telefone sich anmelden, welche Anrufe wohin gehen, welche Fehler auftreten. Es ist das wichtigste Werkzeug, wenn etwas nicht klappt.

![Die Seite Protokoll](img/de-logs.webp "Filter oben, darunter die Einträge mit Zeit, Stufe, Bereich und Text.")

<!-- keywords: Log, Logs, Logdatei, Fehlersuche, Debug, Diagnose, Ereignisse, Meldungen -->

## Die Liste lesen {#lesen}

Jeder Eintrag hat:

- **Zeit** auf die Millisekunde genau,
- **Stufe**: *Debug* (sehr ausführlich), *Info* (normale Vorgänge), *Warn* (etwas ist ungewöhnlich) oder *Error* (etwas ist schiefgegangen). Warnungen und Fehler sind farbig markiert.
- **Bereich**: welcher Teil der Anlage den Eintrag geschrieben hat,
- **Text** mit Details wie Nummer, IP-Adresse oder Fehlermeldung.

Log-Texte sind immer englisch und klein geschrieben, damit sie sich leicht suchen und an den Support weitergeben lassen.

| Bereich | Was dort steht |
|---|---|
| `core` | Start, Stopp, Neustart, Updates |
| `http` | Aufrufe der Weboberfläche |
| `api` | Änderungen über die API |
| `sip` | Anmeldungen der Telefone, Anrufe, Trunks |
| `rtp` | Sprachverbindungen, Ports, Codecs |
| `security` | Fehlversuche und Sperren |
| `db` | Datenbank |
| `provisioning` | Telefone, die ihre Konfiguration oder Firmware holen |
| `backup` | Sicherungen und Wiederherstellungen |

## Filtern und suchen {#filtern}
<!-- keywords: Filter, suchen, Stufe, Bereich, live -->

- **Im Protokoll suchen:** Zeigt nur Einträge, die den Text enthalten, zum Beispiel eine Nebenstelle (`105`), eine IP-Adresse oder `error`.
- **Bereich:** Nur einen Bereich zeigen, etwa `sip`.
- **Stufe:** *Nur Fehler*, *Warnungen und Fehler*, *Info und höher* oder *Debug und höher*.
- **Live:** Neue Einträge erscheinen laufend oben. Schalte es aus, um in Ruhe zu lesen, ohne dass die Liste weiterläuft.

Die Seite hält die letzten 5000 Einträge im Speicher. Ältere stehen in den Protokolldateien.

## Exportieren {#export}

**Exportieren** lädt die gerade gefilterten Einträge als Textdatei herunter. Praktisch, um sie einem Kollegen oder dem Provider zu schicken.

## Detailstufen einstellen {#stufen}
<!-- keywords: Loglevel, Debug einschalten, SIP Debug, ausführlich -->

Unter **Detailstufen** stellst du ein, was überhaupt mitgeschrieben wird: eine Stufe für alle Bereiche und auf Wunsch eine eigene pro Bereich („wie alle“ übernimmt die allgemeine).

> [!TIP]
> Bei Problemen mit Telefonen oder dem Provider stelle den Bereich `sip` auf **Debug**, versuche es noch einmal und schau dann ins Protokoll. Dort stehen die vollständigen SIP-Nachrichten. Danach wieder zurückstellen, denn Debug erzeugt sehr viel Text.

Die Änderung gilt sofort, ohne Neustart.

## Protokolldateien {#dateien}
<!-- keywords: Logdatei herunterladen, gz, alte Logs, Ordner logs -->

Alles wird zusätzlich in Dateien im Ordner `data\logs` geschrieben, eine Datei pro Tag. Ältere Dateien werden komprimiert (`.gz`). **Protokolldateien** zeigt die Liste, ein Klick lädt eine Datei herunter.

Wie viele Tage die Dateien aufbewahrt werden, stellst du unter [Einstellungen → System](settings#allgemein) ein. Dort lässt sich auch einschalten, dass das Protokoll zusätzlich im Konsolenfenster erscheint.

Das Protokoll sehen nur Administratoren.
