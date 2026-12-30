# Am Telefon: Codes und Bedienung

Dieses Kapitel ist für alle, die mit den Telefonen arbeiten. Es fasst alle Tastencodes der Anlage zusammen und erklärt die wichtigsten Funktionen am Telefon. Zum Ausdrucken und Weitergeben gedacht.

<!-- keywords: Tastencodes, Kennziffern, Sterncodes, Feature Codes, Codes, Bedienung, Spickzettel, Kurzanleitung, Mitarbeiter -->

## Alle Codes auf einen Blick {#codes}

| Code | Funktion |
|---|---|
| `101` | interne Nebenstelle, Gruppe, Kette, Warteschlange, Sprachmenü oder Mailbox direkt anrufen |
| `0` + Nummer | nach draußen telefonieren (Amtsholung, je nach [ausgehender Route](routing#ausgehend)) |
| `110`, `112` | Notruf, geht immer, auch ohne `0` |
| `*8` | einen Anruf heranholen, der in deiner Gruppe klingelt |
| `**101` | den Anruf heranholen, der bei 101 klingelt |
| `*97` | eigenen Anrufbeantworter abhören |
| `*97` + Nummer | einen anderen Anrufbeantworter abhören, zum Beispiel `*97800` (PIN nötig) |
| `*98` | eine Ansage am Telefon aufnehmen |
| `*45` | bei allen eigenen Warteschlangen anmelden |
| `*46` | bei allen eigenen Warteschlangen abmelden |
| `*47` | Pause in den Warteschlangen ein/aus |
| `*0` + Kurzwahl | Kontakt aus dem Telefonbuch anrufen, zum Beispiel `*012` |
| `*21` + Ziel | alle Anrufe umleiten, zum Beispiel `*2100171234567`; `*21` allein schaltet aus |
| `*61` + Ziel | umleiten, wenn du nicht abnimmst; `*61` allein schaltet aus |
| `*67` + Ziel | umleiten, wenn besetzt ist; `*67` allein schaltet aus |
| `*76` | Nicht stören ein/aus |
| `*31` + Nummer | diesen einen Anruf nach draußen ohne deine Nummer führen |
| `*32` | Rufnummer unterdrücken dauerhaft ein/aus |
| `*30` | den letzten externen Anrufer sperren |
| `70` | ein Gespräch parken (dorthin vermitteln) |
| `71` bis `79` | ein geparktes Gespräch übernehmen |
| `850` … | einen [Konferenzraum](conferences) betreten (Nummern legt der Administrator fest) |
| `*1` im Gespräch | Aufzeichnung starten, pausieren, fortsetzen (wenn erlaubt) |

Die Codes mit Stern kann der Administrator unter [Einstellungen → Codes](settings#codes) ändern oder abschalten. Dort steht auch, welche Codes bei euch gelten.

## Anrufen und annehmen {#anrufen}

- **Intern:** einfach die Nummer wählen, zum Beispiel `102`.
- **Extern:** `0` vor die Nummer, zum Beispiel `0 030 1234567` oder `0 0171 2345678`. Ortsgespräche gehen ohne Vorwahl, wenn beim Trunk die Ortsvorwahl eingetragen ist.
- **Aus dem Telefonbuch:** Verzeichnis-Taste → *CapyPBX*. Die Amtsholung fügt die Anlage selbst hinzu.
- Mit einem Headset oder der Lautsprechertaste nimmst du Anrufe freihändig an.

## Halten und Makeln {#halten}
<!-- keywords: halten, Hold, Musik, makeln, zwei Gespräche -->

Drücke während eines Gesprächs **Halten** (Hold). Der Gesprächspartner hört die [Musik beim Halten](audio#halten). Mit **Fortsetzen** (Resume) bist du wieder verbunden. Mit zwei Gesprächen wechselst du per Leitungstaste hin und her (Makeln).

## Vermitteln (weiterverbinden) {#vermitteln}
<!-- keywords: vermitteln, weiterverbinden, Transfer, übergeben, blind, Rückfrage, attended -->

**Blind vermitteln** (ohne Rückfrage):

1. Während des Gesprächs **Transfer** drücken.
2. Die Zielnummer wählen.
3. Sofort noch einmal **Transfer** drücken (oder auflegen, je nach Modell).

Das Ziel klingelt, der Anrufer hört Wartemusik. Nimmt niemand ab, klingelt der Anruf wieder bei dir.

**Mit Rückfrage vermitteln:**

1. Während des Gesprächs **Transfer** drücken.
2. Die Zielnummer wählen und warten, bis der Kollege abhebt. Der Anrufer hört Wartemusik.
3. Kurz ankündigen („Ich habe Frau Meier für dich“), dann **Transfer** drücken. Anrufer und Kollege sind verbunden.

Noch schneller geht es mit einer [Leuchttaste](linekeys): Während des Gesprächs auf die Taste des Kollegen drücken.

## Heranholen (Pickup) {#heranholen}

Klingelt es bei einem Kollegen und du willst abnehmen:

- `*8` holt einen Anruf aus deiner eigenen Gruppe heran,
- `**` und die Nummer des Kollegen, zum Beispiel `**102`, holt genau dessen Anruf,
- oder du drückst seine blinkende [Leuchttaste](linekeys).

## Nicht stören {#nicht-stoeren}
<!-- keywords: DND, nicht stören, Ruhe, stumm -->

Mit `*76`, der DND-Taste des Telefons oder auf der Seite [Nebenstellen](extensions#details) schaltest du „Nicht stören“ ein, noch einmal `*76` schaltet es aus. Eine Ansage bestätigt den neuen Zustand. Anrufe gelten dann als besetzt: Es greift deine Weiterleitung „Bei besetzt“ oder dein Anrufbeantworter. Gruppen und Warteschlangen überspringen dich.

## Anrufbeantworter {#anrufbeantworter}

Leuchtet die Nachrichtenlampe, drückst du die Nachrichtentaste (oder wählst `*97`). Menü: [[1]] abhören, [[2]] Begrüßung aufnehmen. Beim Abhören: [[1]] wiederholen, [[7]] löschen, [[9]] nächste. Mehr unter [Anrufbeantworter](voicemail#abhoeren).

## Warteschlangen (für Agenten) {#agenten}

- `*45` zu Arbeitsbeginn: Du bekommst Anrufe aus allen Warteschlangen, in denen du Agent bist.
- `*47` für eine kurze Pause, noch einmal `*47` beendet sie.
- `*46` zum Feierabend.

Eine Ansage bestätigt jeweils.

## Ansage aufnehmen {#ansage}

`*98`, dann die Nummer der Ansage (steht in [Ansagen & Musik](audio#aufnehmen) hinter dem `#`) und [[#]]. Nach dem Ton sprechen, mit [[#]] beenden, dann [[1]] anhören, [[2]] speichern, [[3]] neu aufnehmen.

## Weiterleitung einrichten {#weiterleitung}
<!-- keywords: Rufumleitung, Umleitung, umleiten, *21, *61, *67, Handy -->

Am Telefon schaltest du Umleitungen selbst:

- `*21` und das Ziel leitet **alle** Anrufe um, zum Beispiel `*21102` zum Kollegen oder `*2100171234567` aufs Handy (mit Amtsholung `0`).
- `*61` und das Ziel leitet um, wenn du **nicht abnimmst**.
- `*67` und das Ziel leitet um, wenn **besetzt** ist.
- Der Code allein (oder dasselbe Ziel noch einmal) schaltet die Umleitung aus.

Eine Ansage bestätigt jeweils. Ein ungültiges Ziel lehnt die Anlage mit einer Ansage ab. Dieselben Umleitungen sieht und ändert der Administrator auf der Seite [Nebenstellen](extensions#weiterleiten), dort gibt es zusätzlich „wenn offline“.

## Rufnummer unterdrücken {#unterdruecken}
<!-- keywords: CLIR, anonym, Nummer unterdrücken, verbergen, *31, *32 -->

- `*31` vor der Nummer, zum Beispiel `*3100301234567`, führt nur diesen einen Anruf ohne deine Nummer.
- `*32` schaltet die Unterdrückung dauerhaft ein, noch einmal `*32` wieder aus.

Das gilt für Anrufe nach draußen. Intern sehen Kollegen deine Nummer weiterhin.

## Anrufer sperren {#sperren}
<!-- keywords: sperren, blockieren, Werbeanruf, Spam, *30, Sperrliste -->

Direkt nach einem lästigen Anruf `*30` wählen: Die Nummer des letzten externen Anrufers kommt auf die [Sperrliste](security#sperrliste) und wird künftig abgewiesen. Eine Ansage bestätigt die Nummer. Entsperren kann ein Administrator auf der Seite [Sicherheit](security#sperrliste).

## Gespräch parken {#parken}
<!-- keywords: parken, Parkplatz, Park, übernehmen, 70, 71 -->

Du willst ein Gespräch an einem anderen Telefon weiterführen oder einem Kollegen geben, weißt aber nicht, wo er gerade ist:

1. Das Gespräch zur `70` vermitteln (wie beim [blinden Vermitteln](#vermitteln)).
2. Die Ansage nennt den Parkplatz, zum Beispiel `71`. Der Anrufer hört Wartemusik.
3. An einem beliebigen Telefon `71` wählen, schon ist das Gespräch dort.

Holt niemand das Gespräch ab, klingelt es nach zwei Minuten wieder bei dir. Mit einer [Park-Taste](linekeys#typen) siehst du, welcher Platz belegt ist, und übernimmst mit einem Druck. Nummern und Zeit legt der Administrator auf der Seite [Gruppen](groups#parken) fest.

## Konferenz {#konferenz}
<!-- keywords: Konferenz, Telefonkonferenz, Konferenzraum, mehrere, *6 -->

Wähle die Nummer eines [Konferenzraums](conferences), zum Beispiel `850`, und gib nach der Ansage die PIN mit [[#]] ein, falls der Raum eine hat. Im Raum:

- [[*]] [[6]] schaltet dich stumm bzw. wieder laut,
- [[#]] sagt, wie viele Teilnehmer im Raum sind.

Ein kurzer Ton zeigt an, wenn jemand dazukommt oder geht.

## Gespräch aufzeichnen {#aufzeichnen}
<!-- keywords: aufzeichnen, Aufnahme, mitschneiden, *1 -->

Hat der Administrator das [Aufzeichnen auf Wunsch](recording#auf-wunsch) erlaubt, tippst du während des Gesprächs `*1`: Beide Seiten hören „Dieses Gespräch wird aufgezeichnet“. Noch einmal `*1` pausiert die Aufzeichnung (ein Ton), ein weiteres `*1` setzt sie fort.
