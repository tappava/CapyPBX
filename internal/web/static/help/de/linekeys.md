# Tasten & Besetztlampen (BLF)

Yealink-Telefone haben Funktionstasten mit Leuchten neben dem Display. Die Anlage belegt sie für dich: mit der eigenen Leitung, mit **Besetztlampen** (BLF) für Kollegen, mit **Kurzwahlen** und Funktionen wie Mailbox oder Nicht stören. Gemeinsame Tasten legst du einmal in einer [Vorlage](phones#vorlagen) fest. Die Telefone laden die Belegung automatisch.

<!-- keywords: BLF, Besetztlampenfeld, Leuchttaste, Funktionstaste, Zielwahltaste, Linetaste, DSS, Kollegen sehen, Tastenbelegung, Mailboxtaste, Nicht stören Taste -->

## Tasten belegen {#belegen}

1. Öffne **Nebenstellen** und klicke auf die Person.
2. Klicke rechts auf **Tasten**. Der Dialog zeigt die Tasten so, wie sie am Telefon liegen: links und rechts neben dem Display, zehn Tasten pro Seite.
3. Klicke auf eine Taste und wähle darunter **Art**, **Ziel** und **Beschriftung**.
4. **Speichern.** Die Telefone laden ihre Tasten sofort neu.

![Tasten einer Nebenstelle](img/de-ext-linekeys.webp "Gestrichelte Tasten kommen aus der Vorlage, Taste 2 und 10 hat die Person selbst belegt.")

| Feld | Bedeutung |
|---|---|
| **Art** | Was die Taste tut, siehe [Tastentypen](#typen). |
| **Ziel** | Bei BLF die Nebenstelle des Kollegen, bei Kurzwahl und Rufumleitung die Rufnummer. Leerzeichen und Bindestriche sind erlaubt. |
| **Beschriftung** | Text im Display neben der Taste. Leer = Name bzw. Nummer. |

- **Ziehen** einer Taste auf eine andere tauscht die beiden.
- Gibt es mehr als zehn Tasten, wechselst du oben mit **Seite 1, 2, 3** die Seite.
- Tasten, die das Modell nicht hat, sind blass dargestellt. Das Telefon ignoriert sie.

## Tasten aus der Vorlage {#vorlage}
<!-- keywords: Vorlage Nebenstelle, Tastenvorlage, neues Telefon, Telefon tauschen, Tasten erben -->

Oben im Dialog wählst du die **Vorlage dieser Nebenstelle**. Ihre Tasten erscheinen **gestrichelt** mit dem Zusatz „aus Vorlage“. So musst du gleiche Tasten nicht bei jeder Person neu anlegen. Wie du eine Vorlage mit Tasten anlegst, steht unter [Vorlagen](phones#vorlagen).

- Belegst du eine gestrichelte Taste selbst, **überschreibt** deine Belegung die Vorlage, aber nur für diese Taste.
- **Leer (Taste der Vorlage ausblenden)** macht eine Taste der Vorlage für diese Person frei.
- Die Auswahl **Wie Vorlage** nimmt die eigene Belegung einer Taste wieder zurück. **Eigene Belegung entfernen** tut das für alle Tasten.

> [!TIP]
> Die Vorlage hängt an der Person, nicht am Gerät. Bekommt jemand ein neues Telefon und du weist es seiner Nebenstelle zu, lädt das Telefon dieselben Tasten und Einstellungen.

## Die Tastentypen {#typen}

- **Eigene Leitung:** Normalerweise Taste 1. Zeigt die eigene Nebenstelle, damit lassen sich auch mehrere Gespräche halten.
- **Leuchttaste (BLF):** Zeigt den Zustand eines Kollegen:
  - aus: frei
  - blinkt: es klingelt bei ihm
  - leuchtet: er telefoniert
  - Ein Druck, wenn er frei ist, **ruft ihn an**. Ein Druck, während es bei ihm klingelt, **holt den Anruf heran**. Ein Druck während eines eigenen Gesprächs **vermittelt** das Gespräch zu ihm.
- **Parkplatz:** Leuchtet, solange auf diesem [Parkplatz](groups#parken) ein Gespräch wartet. Ein Druck übernimmt es, ein Druck während eines eigenen Gesprächs parkt es dort.
- **Konferenzraum:** Eine Leuchttaste (BLF) mit der Nummer eines [Konferenzraums](conferences) leuchtet, solange jemand im Raum ist. Ein Druck betritt den Raum.
- **Kurzwahl:** Wählt eine feste Nummer, zum Beispiel das Handy des Chefs oder den Lieferanten. Externe Nummern mit Amtsholung eintragen, zum Beispiel `00171 2345678`.
- **Mailbox:** Ruft die eigene [Mailbox](voicemail) ab (`*97`).
- **Nicht stören:** Schaltet „Nicht stören“ ein und aus (über den Code `*76`, so weiß auch die Anlage davon).
- **Gruppen-Übernahme:** Holt einen Anruf heran, der gerade in der eigenen Gruppe klingelt (`*8`).
- **Vermitteln, Halten, Konferenz:** Die Funktionen des laufenden Gesprächs auf einer eigenen Taste.
- **Rufumleitung:** Schaltet eine Umleitung auf die eingetragene Nummer ein und aus (über den Code `*21`).
- **Telefonbuch, Anrufliste:** Öffnen das [Telefonbuch](phonebook) der Anlage bzw. die Anrufliste des Telefons.

## Aus Gruppen vorschlagen {#vorschlag}

**Aus Gruppen vorschlagen** belegt die Tasten der Person mit allen Kollegen, die mit dieser Person in einer [Gruppe](groups) sind. Der Vorschlag wird erst mit **Speichern** übernommen, du kannst ihn vorher anpassen.

> [!TIP]
> Wie viele Tasten ein Telefon hat, hängt vom Modell ab. Ein T46U hat 10 Tasten am Display, die auf mehreren Seiten weitergehen. Mehr Tasten als vorhanden zeigt das Telefon auf weiteren Seiten oder gar nicht.

## Technischer Hintergrund {#technik}

Die Leuchten funktionieren über SIP-Abonnements (Dialog-Status nach RFC 4235). Das Telefon abonniert den Status der Kollegen bei der Anlage, und die Anlage meldet jede Änderung sofort. Auf die gleiche Weise funktioniert die Nachrichtenlampe für neue Mailbox-Nachrichten (MWI). Siehe [Glossar](glossary).
