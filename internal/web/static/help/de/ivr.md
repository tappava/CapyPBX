# Sprachmenüs

Ein Sprachmenü (IVR) begrüßt Anrufer mit einer Ansage und leitet sie per Tastendruck weiter: „Für den Vertrieb drücken Sie die 1, für den Support die 2 …“. Menüs lassen sich verschachteln, und Anrufer können auf Wunsch direkt eine Durchwahl wählen.

![Sprachmenüs](img/de-ivr.webp "Links die Menüs mit ihrer Tastenbelegung, rechts der Testanruf-Simulator.")

<!-- keywords: IVR, Menü, Auswahlmenü, Tastenwahl, Telefonmenü, Sprachdialog, Ansage mit Auswahl, Durchwahl -->

## Menü anlegen {#anlegen}

1. Lege zuerst die Ansage an, die das Menü abspielt, unter [Ansagen & Musik](audio). Zum Beispiel „Begrüßung Hauptmenü“: „Willkommen bei Muster GmbH. Für den Vertrieb drücken Sie die 1 …“
2. Öffne **Sprachmenüs → Neues Sprachmenü**.
3. Fülle die Felder aus und belege die Tasten.
4. **Speichern** und mit dem [Simulator](#simulator) testen.
5. Damit Anrufer von außen ins Menü kommen, richte eine [eingehende Route](routing#eingehend) auf das Sprachmenü.

![Sprachmenü bearbeiten](img/de-ivr-dialog.webp "Ansage, Zeiten und die Belegung jeder Taste.")

## Die Felder {#felder}

| Feld | Bedeutung |
|---|---|
| **Name** | Zum Beispiel „Hauptmenü“. |
| **Nummer** | Optional, um das Menü intern anzurufen (zum Testen praktisch). |
| **Menüansage** | Die Ansage mit den Auswahlmöglichkeiten. |
| **Ansage bei falscher Eingabe** | Eigene Ansage für falsche Tasten. Leer = „Diese Eingabe ist ungültig.“ |
| **Sprache** | Sprache des Menüs: „Sprache des Anrufers“ (bei Anrufen von außen die Standardsprache der Anlage) oder fest Deutsch bzw. Englisch. Eigene Ansagen spielen in dieser Sprache, sofern es sie gibt. |
| **Wartezeit auf Eingabe (s)** | Wie lange nach der Ansage auf eine Taste gewartet wird. |
| **Wiederholungen** | Wie oft das Menü bei keiner oder falscher Eingabe wiederholt wird. |
| **Ohne Eingabe weiter zu** | Ziel, wenn nach allen Wiederholungen nichts gedrückt wurde, zum Beispiel der Empfang. Ohne Ziel legt die Anlage auf. |
| **Anrufer dürfen eine interne Nummer direkt wählen** | Durchwahl: Wer die Nummer einer Nebenstelle kennt, kann sie während der Ansage eintippen. |

## Tasten belegen {#tasten}
<!-- keywords: Taste 1, Taste 9, Sternchen, Raute, Untermenü, zurück, wiederholen, Sprache wechseln -->

Mit **Taste hinzufügen** belegst du die Tasten 0 bis 9, `*` und `#`. Jede Taste nur einmal. Mögliche Aktionen:

| Aktion | Wirkung |
|---|---|
| Nebenstelle, Gruppe, Kette, Warteschlange, Anrufbeantworter | verbindet zum gewählten Ziel |
| Sprachmenü | öffnet ein **Untermenü** |
| Externe Nummer | leitet nach draußen weiter, zum Beispiel an einen Notdienst |
| **Sprache** | wechselt die Sprache (Deutsch/Englisch) und spielt das Menü neu |
| **Menü wiederholen** | spielt die Ansage noch einmal |
| **Zurück zum vorherigen Menü** | geht aus einem Untermenü eine Ebene zurück |
| **Auflegen** | beendet den Anruf |

> [!TIP]
> Bewährt hat sich: `9` für „English please“, `*` zum Wiederholen und `0` zum Empfang. Nenne in der Ansage nur die Tasten, die wirklich belegt sind.

## Testanruf-Simulator {#simulator}
<!-- keywords: testen, Simulation, ausprobieren, Testanruf -->

Rechts auf der Seite spielst du ein Menü ohne Telefon durch:

1. Wähle das **Menü** und die **Sprache**.
2. Gib bei **Eingaben** die Tasten ein, die ein Anrufer nacheinander drückt, getrennt durch Komma. Eine leere Eingabe bedeutet „nichts gedrückt“. Beispiel: `7, 2` heißt „erst 7, dann 2“, `, , ` heißt dreimal nichts.
3. **Testanruf starten.**

Die Anlage zeigt Schritt für Schritt, was passiert: welches Menü, welche Ansage, welche Eingabe, ob sie ungültig war, und wohin der Anruf am Ende geht.

## So läuft ein Anruf durchs Menü {#ablauf}

1. Die Menüansage spielt. Schon während der Ansage darf der Anrufer drücken.
2. Gültige Taste: Die Aktion wird ausgeführt.
3. Ungültige Taste: Hinweis „ungültig“, dann das Menü erneut.
4. Keine Taste innerhalb der Wartezeit: „Wir haben keine Eingabe erhalten“, dann das Menü erneut.
5. Nach allen Wiederholungen geht es zum Ziel bei „Ohne Eingabe weiter zu“ oder der Anruf endet.
