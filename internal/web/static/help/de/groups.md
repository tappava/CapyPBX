# Gruppen

Eine Gruppe fasst mehrere Nebenstellen zusammen, zum Beispiel „Vertrieb“ oder „Empfang“. Ein Anruf an die Gruppe klingelt bei den Mitgliedern, je nach Klingelstrategie gleichzeitig oder nacheinander. Eine Person kann in beliebig vielen Gruppen sein.

![Gruppen und Ketten](img/de-groups.webp "Die Seite „Gruppen & Ketten“: oben die Anrufketten, darunter die Gruppen, rechts die Kennziffern.")

<!-- keywords: Sammelruf, Rufgruppe, Hunt Group, Team, Abteilung, Klingelgruppe -->

## Gruppe anlegen {#anlegen}

1. Öffne **Gruppen & Ketten** und klicke auf **Neue Gruppe**.
2. Gib einen **Namen** ein, zum Beispiel „Vertrieb“.
3. Optional eine **Nummer**, zum Beispiel `600`. Damit ist die Gruppe auch intern direkt anrufbar. Ohne Nummer erreichst du sie über eingehende Routen, Ketten oder Sprachmenüs.
4. Wähle die **Klingelstrategie** und die **Klingeldauer je Mitglied**.
5. Hake die **Mitglieder** an und bringe sie per Ziehen oder Pfeilen in die gewünschte Reihenfolge.
6. **Speichern.**

![Gruppe bearbeiten](img/de-group-dialog.webp "Mitglieder anhaken und sortieren. Die Reihenfolge zählt bei „der Reihe nach“.")

## Klingelstrategien {#strategien}
<!-- keywords: gleichzeitig, nacheinander, der Reihe nach, reihum, round robin, längste Zeit frei, linear, parallel -->

| Strategie | So klingelt es |
|---|---|
| **alle gleichzeitig** | Alle freien Mitglieder klingeln zugleich. Wer zuerst abhebt, hat das Gespräch, bei den anderen hört es auf. |
| **der Reihe nach** | In der eingestellten Reihenfolge, jedes Mitglied für die Klingelzeit, dann das nächste. |
| **längste Zeit frei zuerst** | Wer am längsten nicht telefoniert hat, klingelt zuerst, dann der Nächste. Verteilt die Arbeit gerecht. |
| **reihum** | Wie der Reihe nach, aber jeder Anruf beginnt beim nächsten Mitglied (Round Robin). |

Die **Klingeldauer je Mitglied** (in Sekunden) gilt für alle Strategien außer „alle gleichzeitig“. Bei „gleichzeitig“ klingelt die Gruppe bis zu 60 Sekunden.

Mitglieder, die gerade telefonieren, „Nicht stören“ an haben oder offline sind, werden übersprungen. Ist niemand frei, gilt die Gruppe als besetzt. In einer [Anrufkette](chains) geht es dann mit der nächsten Stufe weiter.

## Was passiert, wenn niemand abhebt? {#niemand}

Klingelt eine Gruppe allein, endet der Anruf nach Ablauf der Zeit unbeantwortet. Damit ein Anruf nicht verloren geht, gibt es drei Wege:

- Die Gruppe in eine [Anrufkette](chains) einbauen, zum Beispiel mit dem Anrufbeantworter als letzte Stufe.
- Eine [Zeitregel](timectl) an die Gruppe hängen, die außerhalb der Öffnungszeiten woanders hinleitet.
- Statt einer Gruppe eine [Warteschlange](queues) verwenden, in der Anrufer warten.

## Anrufe heranholen (Pickup) {#heranholen}
<!-- keywords: Pickup, heranholen, übernehmen, Anruf abnehmen für Kollegen, *8, ** -->

Klingelt das Telefon eines Kollegen, kannst du den Anruf an deinem Telefon annehmen:

| Code | Wirkung |
|---|---|
| `*8` | Holt einen Anruf heran, der gerade bei einem Mitglied **deiner eigenen Gruppen** klingelt. |
| `**101` | Holt den Anruf heran, der gerade bei **Nebenstelle 101** klingelt (gezieltes Heranholen). |

Noch bequemer geht es mit einer [Leuchttaste](linekeys): Blinkt sie, nimmst du den Anruf mit einem Druck an.

## Gespräche parken {#parken}
<!-- keywords: parken, Parkplatz, Call Park, 70, 71, übernehmen -->

Rechts auf der Seite steht die Karte **Gespräche parken** mit allen Parkplätzen und wer dort gerade wartet. Ein Gespräch, das jemand zur Parknummer vermittelt, wartet mit Musik auf dem ersten freien Platz. Jedes Telefon übernimmt es, indem es den Platz wählt. Die Bedienung am Telefon steht unter [Am Telefon](phone-usage#parken).

**Bearbeiten** (nur Administratoren):

| Feld | Bedeutung |
|---|---|
| **Parken einschalten** | Schaltet die Funktion ein oder aus. |
| **Parknummer** | Dorthin vermitteln, um auf dem ersten freien Platz zu parken. Standard `70`. |
| **Erster Platz** und **Anzahl Plätze** | Standard `71` bis `79`. Die Nummern dürfen keiner Nebenstelle oder Gruppe gehören. |
| **Zurück zum Parkenden nach (s)** | Holt niemand das Gespräch ab, klingelt es nach dieser Zeit wieder bei dem, der geparkt hat. |
| **Wenn der Parkende nicht abnimmt** | Dann geht das Gespräch an dieses Ziel, zum Beispiel die Zentrale. Leer = auflegen. |

Mit einer [Park-Taste](linekeys#typen) je Platz sehen Kollegen, wo ein Gespräch wartet.

## Vermitteln {#vermitteln}

Weiterverbinden funktioniert mit der Transfer-Taste des Telefons, blind oder mit Rückfrage. Die Bedienung am Telefon beschreibt [Am Telefon](phone-usage#vermitteln).

## Gruppe löschen {#loeschen}

**Löschen** im Dialog entfernt die Gruppe. Wird sie noch von einer Route, Kette, Warteschlange oder einem Sprachmenü verwendet, nennt die Anlage den Namen und löscht nichts.
