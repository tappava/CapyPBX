# Warteschlangen

In einer Warteschlange warten Anrufer, bis ein Mitarbeiter (Agent) frei ist. Sie hören eine Begrüßung, Wartemusik und auf Wunsch ihre Position. Ideal für Hotline, Support oder Bestellannahme, wenn mehr Anrufe kommen, als gleichzeitig angenommen werden können.

![Warteschlangen](img/de-queues.webp "Pro Warteschlange: Kennzahlen, wartende Anrufer und der Zustand jedes Agenten.")

<!-- keywords: Queue, Callcenter, Hotline, Wartefeld, Agent, Agenten, Service Level, Warteposition -->

## Warteschlange anlegen {#anlegen}

**Neue Warteschlange** öffnet den Dialog:

![Warteschlange bearbeiten](img/de-queue-dialog.webp "Alle Einstellungen einer Warteschlange.")

| Feld | Bedeutung |
|---|---|
| **Name** | Zum Beispiel „Support“. |
| **Nummer** | Interne Nummer, zum Beispiel `650`. Optional, Routen können die Warteschlange auch ohne Nummer erreichen. |
| **Klingelstrategie** | Wie die freien Agenten klingeln: alle gleichzeitig, der Reihe nach, längste Zeit frei zuerst (Standard) oder reihum. Siehe [Gruppen](groups#strategien). |
| **Klingeldauer je Mitglied** | Wie lange ein Agent klingelt, bevor der nächste dran ist. |
| **Maximale Wartezeit (s)** | Nach dieser Zeit verlässt der Anrufer die Warteschlange und geht zum Überlauf. |
| **Agenten** | Die Nebenstellen, die Anrufe aus dieser Warteschlange annehmen. Haken = Agent, die Reihenfolge (Ziehen oder Pfeile) zählt bei „der Reihe nach“. |
| **Begrüßung** | Eine eigene [Ansage](audio) zu Beginn. Ohne sie spielt die eingebaute: „Bitte haben Sie einen Moment Geduld …“ |
| **Wartemusik** | Eine eigene [Wartemusik](audio#wartemusik). „Eingebaute Musik“ spielt die mitgelieferte Melodie. |
| **Position ansagen** / **Position alle … s** | Sagt dem Anrufer regelmäßig seine Position („Sie sind in der Warteschlange an Position 2“). |
| **Überlauf zu** | Ziel, wenn die maximale Wartezeit abläuft: Nebenstelle, Gruppe, Kette, andere Warteschlange, Sprachmenü, Anrufbeantworter oder externe Nummer. Ohne Ziel: Ansage „Leider ist zurzeit niemand erreichbar“ und Auflegen. |
| **Sofort zum Überlauf, wenn kein Agent angemeldet ist** | Niemand angemeldet? Dann wartet der Anrufer nicht umsonst, sondern geht direkt zum Überlauf. |
| **Servicelevel-Zeit (s)** | Grenze für die Kennzahl „Servicelevel“, zum Beispiel 30 Sekunden. |
| **Nachbearbeitung (s)** | Pause nach jedem Gespräch, bevor der Agent den nächsten Anruf bekommt (Wrap-up). |

## Agenten an- und abmelden {#agenten}
<!-- keywords: anmelden, abmelden, Pause, *45, *46, *47, einloggen, ausloggen -->

Nur **angemeldete** Agenten bekommen Anrufe. Anmelden geht auf zwei Wegen:

- **Am Telefon:** `*45` meldet dich bei allen Warteschlangen an, in denen du Agent bist, `*46` meldet dich ab, `*47` schaltet die Pause ein und aus. Eine Ansage bestätigt das.
- **Auf der Seite:** Neben jedem Agenten stehen **Anmelden**, **Abmelden**, **Pause** und **Pause beenden**.

Die Zustände eines Agenten:

| Zustand | Bedeutung |
|---|---|
| **Frei** | angemeldet und frei, bekommt den nächsten Anruf |
| **Klingelt** | ein Anruf aus der Warteschlange klingelt gerade |
| **Im Gespräch** | telefoniert (auch bei Gesprächen außerhalb der Warteschlange) |
| **Nachbearbeitung** | Gespräch gerade beendet, die Nachbearbeitungszeit läuft |
| **Pause** | angemeldet, bekommt aber vorübergehend keine Anrufe |
| **Abgemeldet** | bekommt keine Anrufe aus dieser Warteschlange |
| **Offline** | kein Telefon angemeldet |

## Live-Ansicht und Kennzahlen {#kennzahlen}
<!-- keywords: Statistik, Wartezeit, verlorene Anrufe, Service Level, Auswertung -->

Jede Warteschlange zeigt live die **Wartenden** mit Position und bisheriger Wartezeit und darunter die Agenten. Die Kennzahlen beziehen sich auf die letzten 24 Stunden:

- **Anrufe (24 h):** Anrufe, die in die Warteschlange kamen.
- **Ø Wartezeit:** durchschnittliche Wartezeit bis zur Annahme.
- **Servicelevel (x s):** Anteil der Anrufe, die innerhalb der Servicelevel-Zeit angenommen wurden.
- **Überlauf / aufgelegt:** Anrufer, die zum Überlauf gingen oder vorher aufgelegt haben.

## So läuft ein Anruf durch die Warteschlange {#ablauf}

1. Der Anrufer hört die Begrüßung.
2. Ist ein Agent bereit, klingelt es bei ihm nach der Klingelstrategie. Sonst hört der Anrufer Wartemusik und, wenn eingestellt, regelmäßig seine Position.
3. Hebt ein Agent ab, sind beide verbunden. Danach läuft beim Agenten die Nachbearbeitungszeit.
4. Ist die maximale Wartezeit erreicht (oder ist niemand angemeldet und „Sofort zum Überlauf …“ an), geht der Anrufer zum Überlauf-Ziel.

> [!TIP]
> Leg als Überlauf einen [Anrufbeantworter](voicemail) mit eigener Nummer an, zum Beispiel „Support-Mailbox“. So geht kein Anliegen verloren, und die Nachricht kommt per E-Mail.
