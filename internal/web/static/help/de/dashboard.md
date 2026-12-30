# Übersicht (Dashboard)

Die Übersicht ist die Startseite nach der Anmeldung. Sie zeigt auf einen Blick, was gerade in der Anlage los ist. Alles aktualisiert sich live.

![Die Übersicht](img/de-dashboard.webp "Kennzahlen oben, laufende Gespräche, letzte Anrufe und Anrufe pro Stunde in der Mitte, Trunks und letzte Änderungen rechts.")

<!-- keywords: Dashboard, Startseite, Statistik, Kennzahlen, Übersicht -->

## Die Kennzahlen {#kennzahlen}

Die Kacheln oben sind anklickbar und führen zur passenden Seite.

| Kachel | Bedeutung |
|---|---|
| **Gespräche jetzt** | Anzahl der laufenden Gespräche, auch solche, die gerade klingeln oder in einer Warteschlange oder einem Sprachmenü stecken. Öffnet die [laufenden Gespräche](calls#laufend). |
| **Telefone angemeldet** | Angemeldete Nebenstellen / alle Nebenstellen. 6/8 heißt: zwei Nebenstellen haben gerade kein Telefon angemeldet. |
| **Anrufe heute** | Alle Anrufe seit Mitternacht, darunter die Zahl der angenommenen. Öffnet die [Anrufe](calls) von heute. |
| **Verpasst heute** | Anrufe von außen, die niemand angenommen hat. Anrufer von der [Sperrliste](security) zählen nicht mit. Öffnet die [verpassten Anrufe](calls#filter) von heute. Darunter die durchschnittliche Gesprächsdauer (Ø). |
| **Neue Nachrichten** | Ungehörte Nachrichten auf allen Anrufbeantwortern. |
| **Gesperrte Adressen** | IP-Adressen, die der Schutz gegen Passwort-Raten gerade sperrt. Siehe [Sicherheit](security). |

## Laufende Gespräche {#gespraeche}

Die Tabelle zeigt jeden aktiven Anruf mit Anrufer, Ziel, Status (Klingelt oder Im Gespräch) und Dauer. Externe Anrufe zeigen zusätzlich den Trunk. Auflegen kannst du ein Gespräch auf der Seite [Anrufe](calls#laufend).

## Letzte Anrufe {#letzte-anrufe}
<!-- keywords: Anrufliste, verpasste Anrufe, Verlauf -->

Die letzten acht beendeten Anrufe der ganzen Anlage. **Alle anzeigen** öffnet die vollständige [Anrufliste](calls).

## Anrufe heute pro Stunde {#diagramm}

Das Balkendiagramm zeigt, wie viele Anrufe in jeder Stunde des heutigen Tages begonnen haben. So siehst du die Stoßzeiten.

## Trunks {#trunks}

Hier steht jeder Trunk mit seinem Status, etwa **Registriert** (grün), **Fehler** (rot) oder **Ohne Registrierung**. Details unter [Trunks](trunks#status).

## Letzte Änderungen {#aenderungen}
<!-- keywords: Audit, Änderungsprotokoll, wer hat was geändert -->

Nur für Administratoren: die letzten Einträge des Änderungsprotokolls. Jeder Eintrag zeigt, wer was wann geändert hat, zum Beispiel „admin update extension 105“. Auch Anmeldungen und das Abrufen von SIP-Zugangsdaten werden festgehalten. Das vollständige Protokoll liefert die API unter `/api/v1/audit`.

## Hinweis auf neue Versionen {#update}
<!-- keywords: Update, neue Version, Aktualisierung -->

Gibt es eine neuere Version der Anlage, erscheint oben auf der Übersicht ein Hinweis mit Link zur Veröffentlichung. Die Anlage lädt nichts selbst herunter. Wie du aktualisierst, steht unter [Installation & Betrieb](installation#update), abschalten lässt sich die Prüfung unter [Einstellungen](settings#updates).

Unter dem Titel stehen außerdem die laufende Version und wie lange die Anlage schon läuft.
