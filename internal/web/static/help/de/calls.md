# Anrufe

Die Seite **Anrufe** zeigt alle Anrufe der ganzen Anlage an einer Stelle: wer wann wen angerufen hat, ob jemand rangegangen ist und wie lange gesprochen wurde. Die neuesten stehen oben, und die Liste aktualisiert sich live.

![Die Anrufliste](img/de-calls.webp "Oben die Filter, darunter Suche und Zeitraum, dann die Anrufe mit Ergebnis, Dauer und Weg durch die Anlage.")

<!-- keywords: Anrufliste, Anrufprotokoll, Anrufjournal, Verlauf, letzte Anrufe, verpasste Anrufe, CDR, Gesprächsliste -->

## Filtern und suchen {#filter}
<!-- keywords: verpasst, angenommen, eingehend, ausgehend, intern, aufgezeichnet, heute, Zeitraum, Suche -->

| Filter | Zeigt |
|---|---|
| **Laufend** | Gespräche, die gerade stattfinden, siehe [Laufende Gespräche](#laufend). |
| **Alle** | Alle beendeten Anrufe. |
| **Verpasst** | Anrufe von außen, die niemand angenommen hat. Anrufer von der [Sperrliste](security) zählen nicht dazu. Hat ein Anrufbeantworter abgehoben, gilt der Anruf als angenommen. |
| **Angenommen** | Anrufe, die angenommen wurden. |
| **Eingehend**, **Ausgehend**, **Intern** | Anrufe von außen, nach außen oder zwischen Nebenstellen. |
| **Aufgezeichnet** | Nur für Administratoren: Gespräche mit [Aufzeichnung](recording). |

Das Suchfeld findet Teile von Nummern und Namen, zum Beispiel `030` oder „Müller“. Leerzeichen und Striche in Nummern spielen keine Rolle. Daneben wählst du den Zeitraum: heute, die letzten 7 oder 30 Tage oder alles.

> [!TIP]
> Filter, Zeitraum und Suche stehen in der Adresse der Seite. Du kannst dir also zum Beispiel „Verpasst, heute“ als Lesezeichen speichern.

Zuerst erscheinen die neuesten 100 Anrufe. **Mehr anzeigen** lädt weitere, bis zu 1000. Noch ältere findest du über Suche und Filter.

## Die Spalten {#spalten}
<!-- keywords: Ergebnis, besetzt, keine Antwort, abgebrochen, abgelehnt, Weg, Richtung -->

- **Von** und **An:** Name und Nummer. Namen kommen von der Nebenstelle oder aus dem [Telefonbuch](phonebook).
- **Ergebnis:** angenommen, besetzt, keine Antwort, abgebrochen (der Anrufer hat vorher aufgelegt), abgelehnt, fehlgeschlagen oder gesperrt.
- **Dauer:** Gesprächszeit ab dem Abheben.
- **Weg:** Die Stationen, über die der Anruf durch die Anlage lief, bei externen Anrufen mit dem Trunk in Klammern.

Administratoren haben rechts zwei Tasten: ▶ spielt die Aufzeichnung ab, ⊘ setzt einen externen Anrufer auf die [Sperrliste](security).

## Laufende Gespräche {#laufend}
<!-- keywords: auflegen, Gespräch beenden, aktive Anrufe -->

**Laufend** zeigt jeden aktiven Anruf mit Anrufer, Ziel, Status und Dauer. Mit **Auflegen** beenden Administratoren und Bediener ein Gespräch sofort. Mit der Rolle „Nur ansehen“ fehlt die Taste.

## So kommst du hierher {#wege}

- In der Seitenleiste über **Anrufe**.
- Auf der [Übersicht](dashboard#kennzahlen) über die Kacheln **Gespräche jetzt**, **Anrufe heute** und **Verpasst heute**. Sie öffnen die Liste gleich mit dem passenden Filter.
- Auf der Seite [Nebenstellen](extensions#details) über **Alle anzeigen** unter den letzten Anrufen. Dann siehst du nur Anrufe mit dieser Nummer.
