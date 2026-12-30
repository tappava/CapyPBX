# Gesprächsaufzeichnung

Die Anlage kann Gespräche aufzeichnen: automatisch nach festen Regeln oder auf Wunsch per Code am Telefon. Jede Aufzeichnung ist eine Stereo-WAV-Datei: links der Anrufer, rechts der Angerufene. Anhören dürfen nur Administratoren.

<!-- keywords: Aufzeichnung, aufnehmen, Mitschnitt, Gesprächsmitschnitt, Call Recording, WAV, Aufbewahrung, Datenschutz, DSGVO -->

> **Rechtlicher Hinweis:** Gespräche dürfen in der Regel nur aufgezeichnet werden, wenn alle Beteiligten zustimmen. Lass die Ansage „Dieses Gespräch wird aufgezeichnet“ eingeschaltet und beachte die Gesetze deines Landes.

## Einstellungen {#einstellungen}

Unter **Einstellungen → Aufzeichnung**:

| Einstellung | Bedeutung |
|---|---|
| **Automatisch aufzeichnen** | **Nein**, **Gespräche mit externen Teilnehmern** oder **Alle Gespräche**. |
| **Aufzeichnen auf Wunsch** | Nebenstellen dürfen im Gespräch mit einem Code starten, pausieren und fortsetzen (siehe unten). |
| **Ansage an beide Seiten** | Zu Beginn hören beide „Dieses Gespräch wird aufgezeichnet“. Standardmäßig an. |
| **Aufbewahren (Tage)** | Ältere Aufzeichnungen löscht die Anlage automatisch, Standard 30 Tage. 0 = behalten. |

### Pro Nebenstelle {#nebenstelle}

Im Dialog einer [Nebenstelle](extensions#aufzeichnung) gibt es die Auswahl **Gesprächsaufzeichnung**:

- **Wie in den Einstellungen:** es gilt die Einstellung oben.
- **Immer aufzeichnen:** jedes Gespräch dieser Nebenstelle wird aufgezeichnet, auch interne.
- **Nie aufzeichnen:** Gespräche dieser Nebenstelle werden nie aufgezeichnet, zum Beispiel für Betriebsrat oder Personalabteilung. „Nie“ hat immer Vorrang.

## Aufzeichnen auf Wunsch {#auf-wunsch}

Ist es erlaubt, tippt man während des Gesprächs `*1`:

1. Erstes `*1`: Die Aufzeichnung startet, beide Seiten hören die Ansage.
2. Nächstes `*1`: Pause, beide hören einen kurzen Ton. Die Pause ist in der Datei Stille.
3. Nächstes `*1`: Die Aufzeichnung läuft weiter.

Den Code kannst du unter [Einstellungen → Codes](settings#codes) ändern. Er funktioniert nur mit Telefonen, die Tastentöne nach RFC 2833/4733 senden (die Standardeinstellung fast aller Telefone).

## Aufzeichnungen anhören {#anhoeren}

- Im Reiter **Aufzeichnung** stehen unten alle aufgezeichneten Gespräche. **Aufzeichnung anhören** öffnet einen Player mit **Herunterladen** und **Löschen**.
- Auf der Seite [Anrufe](calls) zeigt der Filter **Aufgezeichnet** alle Gespräche mit Aufzeichnung.
- Auf der Seite [Nebenstellen](extensions#details) haben Gespräche mit Aufzeichnung in der Anrufliste der Nebenstelle eine Taste ▶.
- Auf der [Übersicht](dashboard) tragen laufende Gespräche, die gerade aufgezeichnet werden, das Zeichen **● REC**.

Jedes Anhören und Löschen steht im Änderungsprotokoll (siehe [Letzte Änderungen](dashboard#aenderungen)).

## Wo die Dateien liegen {#dateien}

Im Datenordner unter `recordings/Jahr/Monat/`, eine WAV-Datei je Gespräch (16 kHz, 16 Bit, stereo, rund 4 MB je Minute). Die [Sicherung](backups) enthält die Aufzeichnungen nicht. Sichere den Ordner bei Bedarf selbst.

Gespräche mit dem Codec Opus zeichnet die Anlage nicht auf. Für Nebenstellen, die aufgezeichnet werden sollen, G.722 oder G.711 an erste Stelle setzen (siehe [Codecs](extensions#codecs)).
