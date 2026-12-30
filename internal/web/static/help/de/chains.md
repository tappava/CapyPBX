# Anrufketten

Eine Anrufkette lässt einen Anruf Stufe für Stufe weiterwandern, bis jemand abhebt. Typisches Beispiel für die Hauptnummer: erst 15 Sekunden der Empfang, dann zusätzlich der Vertrieb, und wenn dann noch niemand abhebt, der Anrufbeantworter.

<!-- keywords: Kette, Eskalation, Rufweiterschaltung, Ablauf, Stufen, Rufkette, Anrufverteilung, Call Flow -->

![Anrufkette bearbeiten](img/de-chain-dialog.webp "Jede Zeile ist eine Stufe. Unten erklärt die Vorschau in Worten, was passiert.")

## Kette anlegen {#anlegen}

1. Öffne **Gruppen & Ketten** und klicke auf **Neue Anrufkette**.
2. Gib einen **Namen** ein, zum Beispiel „Zentrale“.
3. Optional eine **Nummer**, damit die Kette auch intern anrufbar ist. Eingehende Routen, Sprachmenüs und Zeitregeln können die Kette auch ohne Nummer als Ziel nutzen.
4. Füge mit **Stufe hinzufügen** die Stufen hinzu und sortiere sie per Ziehen am Griff ⋮⋮ oder mit den Pfeilen. Das × entfernt eine Stufe.
5. Prüfe die **Vorschau** und **speichere**.

## Die Felder einer Stufe {#stufe}

| Feld | Bedeutung |
|---|---|
| **Art** | Benutzer (Nebenstelle), Gruppe, Externe Nummer, Warteschlange, Sprachmenü oder Anrufbeantworter. |
| **Ziel** | Die Nebenstelle, Gruppe usw. Bei „Externe Nummer“ die Nummer mit Amtsholung, zum Beispiel `00171 2345678`. |
| **Sekunden** | Wie lange diese Stufe klingelt, bevor die nächste dazukommt (mindestens 5). |
| **vorherige klingeln weiter** | Ist der Haken gesetzt, hören die Telefone der vorherigen Stufen nicht auf zu klingeln, sondern klingeln zusammen mit der neuen Stufe weiter. |

## Wann geht es zur nächsten Stufe? {#weiter}

Die Kette springt zur nächsten Stufe, wenn

- das Ziel **besetzt** ist (telefoniert, „Nicht stören“, lehnt ab),
- das Ziel **offline** ist (kein Telefon angemeldet),
- in einer Gruppe **niemand frei** ist, oder
- **niemand abhebt**, bevor die Sekunden der Stufe abgelaufen sind.

Nach der letzten Stufe endet der Anruf, wenn deren Zeit abläuft.

## Stufen, bei denen die Anlage abhebt {#lokal}

Warteschlange, Sprachmenü und Anrufbeantworter sind Ziele, bei denen die Anlage selbst abhebt. Sie beenden die Kette: Der Anrufer ist ab dann in der Warteschlange, im Menü oder spricht auf die Mailbox. Sie gehören deshalb ans **Ende** einer Kette.

## Die Vorschau {#vorschau}

Unter den Stufen beschreibt die Anlage in einfachen Sätzen, wie ein Anruf durch die Kette läuft, zum Beispiel:

1. Klingelt bei 101 Anna Becker. Weiter bei besetzt, offline, niemand frei oder keine Antwort nach 15 Sekunden.
2. Gruppe Vertrieb, alle gleichzeitig. Die vorherigen Stufen klingeln weiter. Weiter bei … nach 20 Sekunden.
3. Geht an Anrufbeantworter Support-Mailbox (die Anlage hebt ab).

Die gleiche Beschreibung steht auch in der Liste auf der Seite.

> [!RUFUS]
> Steht dieselbe Person in mehreren Stufen, klingelt ihr Telefon trotzdem nur einmal. Doppelte Anrufe gibt es nicht.

## Typische Ketten {#beispiele}
<!-- keywords: Beispiel, Vorlage, Empfehlung -->

- **Zentrale:** Empfang (15 s) → Gruppe Vertrieb mit „vorherige klingeln weiter“ (20 s) → Anrufbeantworter.
- **Chef mit Handy:** Nebenstelle 101 (20 s) → Externe Nummer Handy (25 s) → Mailbox von 101.
- **Notdienst:** Gruppe Technik (30 s) → Externe Nummer Bereitschaftshandy (60 s).

Wie Anrufe von außen in die Kette kommen, steht unter [Routing](routing#eingehend). Abends und an Feiertagen kann eine [Zeitregel](timectl) die Kette umgehen.
