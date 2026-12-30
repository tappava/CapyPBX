# Ansagen & Musik

Auf dieser Seite verwaltest du alles, was Anrufer hören: eigene Ansagen (für Sprachmenüs, Warteschlangen, Mailboxen), die eingebauten Systemansagen und die Wartemusik.

![Ansagen & Musik](img/de-audio.webp "Eigene Ansagen pro Sprache, Wartemusik und rechts die Musik beim Halten.")

<!-- keywords: Ansage, Audio, Sound, Prompt, Begrüßung, MP3, WAV, Aufnahme, Text zu Sprache, TTS, Musik -->

## Eigene Ansagen {#ansagen}

Eine Ansage hat einen Namen und eine Datei pro Sprache (Deutsch und Englisch). Fehlt eine Sprache, spielt die andere. In der Liste siehst du zu jeder Ansage ihre Nummer (`#3`), wofür sie gedacht ist, und pro Sprache einen Player, die Herkunft (hochgeladen, am Telefon aufgenommen, aus Text) und die Länge.

1. **Neue Ansage**, einen Namen eingeben, zum Beispiel „Begrüßung Hauptmenü“, und optional einen Verwendungszweck („Sprachmenü 500“). Der Zweck ist nur eine Notiz für dich.
2. Für jede Sprache auf einem dieser drei Wege eine Datei hinzufügen:

### Datei hochladen {#hochladen}
<!-- keywords: hochladen, MP3, WAV, Datei, Studio -->

**Hochladen** nimmt eine WAV- oder MP3-Datei. Die Anlage wandelt sie automatisch in das Telefonformat um (16 kHz, mono). Sprechertexte aus dem Tonstudio oder eigene Aufnahmen am PC funktionieren so am besten.

### Am Telefon aufnehmen (*98) {#aufnehmen}
<!-- keywords: *98, aufnehmen, Telefon, selbst sprechen -->

1. Wähle `*98` an einem Telefon.
2. Gib die Nummer der Ansage ein (die Zahl hinter `#` in der Liste) und drücke [[#]].
3. Sprich nach dem Signalton und beende mit [[#]].
4. [[1]] anhören, [[2]] speichern, [[3]] neu aufnehmen.

Die Aufnahme wird in der Sprache der Nebenstelle gespeichert.

### Aus Text erzeugen {#tts}
<!-- keywords: Text-to-Speech, Sprachausgabe, Computerstimme, vorlesen -->

**Aus Text** erzeugt die Ansage mit der Sprachausgabe des Betriebssystems: unter Windows mit den eingebauten Windows-Stimmen, unter Linux mit `pico2wave` oder `espeak-ng`, falls installiert. Es wird nichts ins Internet geschickt. Ob die Sprachausgabe verfügbar ist, steht rechts unten auf der Seite. Den Text kannst du später ändern und die Ansage neu erzeugen.

> [!TIP]
> Eine Computerstimme ist schnell gemacht und gut für den Anfang. Für den professionellen Auftritt lohnt sich eine echte Aufnahme.

Mit ✕ entfernst du die Datei einer Sprache. **Bearbeiten** ändert Name und Zweck oder löscht die Ansage, sofern sie nirgends mehr verwendet wird.

## Eingebaute Systemansagen {#system}

Die Anlage bringt alle Standardansagen auf Deutsch und Englisch mit, gesprochen von natürlich klingenden neuronalen Stimmen, zum Beispiel „Bitte haben Sie einen Moment Geduld“, „Diese Eingabe ist ungültig“, die Mailbox-Menüs und Zahlen. Unter **Eingebaute Systemansagen** kannst du jede anhören. Sie lassen sich nicht ändern. Wo es eine eigene Ansage gibt (Begrüßung der Warteschlange, Mailbox, Sprachmenü), ersetzt diese die Systemansage.

## Wartemusik {#wartemusik}
<!-- keywords: Musik, Warteschleife, Halten, Musik on Hold, MoH, Playlist, Zwischenansage -->

Wartemusik ist als Liste von Titeln organisiert (eine Playlist). Ohne eigene Wartemusik spielt die eingebaute Melodie.

1. **Neue Wartemusik** anlegen, zum Beispiel „Wartemusik Frühling“.
2. **Zufällige Reihenfolge** an oder aus (sonst der Reihe nach).
3. Optional eine **Zwischenansage** wählen und **Alle … Sekunden** festlegen, zum Beispiel alle 45 Sekunden „Wir sind gleich für Sie da“.
4. In der Liste mit **Titel hochladen** WAV- oder MP3-Dateien hinzufügen.

Jede Wartemusik kann in einer [Warteschlange](queues) laufen oder als Musik beim Halten.

### Musik beim Halten {#halten}

Rechts unter **Musik beim Halten** wählst du, was ein Gesprächspartner hört, wenn du ihn am Telefon auf Halten legst oder vermittelst: die eingebaute Musik oder eine deiner Wartemusiken.

> [!WARNING]
> Für öffentlich gespielte Musik (auch in der Warteschleife) können Gebühren an Verwertungsgesellschaften wie die GEMA fällig werden. Verwende GEMA-freie Musik oder die eingebaute Melodie.

## Tastencodes {#codes}

Rechts stehen die wichtigsten Codes rund um Ansagen: `*97` Mailbox abhören, `*98` Ansage aufnehmen, `*45`/`*46` an Warteschlangen an- und abmelden, `*47` Pause. Alle Codes stehen unter [Am Telefon](phone-usage).
