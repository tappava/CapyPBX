# Anrufbeantworter

Die Anlage hat eingebaute Anrufbeantworter (Mailboxen). Eine Mailbox kann zu einer Nebenstelle gehören und abheben, wenn dort niemand rangeht, oder eine eigene Nummer haben, zum Beispiel `800` für den Support. Neue Nachrichten lassen die Nachrichtenlampe am Telefon leuchten, kommen auf Wunsch per E-Mail und lassen sich hier im Browser oder am Telefon abhören.

![Anrufbeantworter](img/de-voicemail.webp "Oben die Nachrichten, darunter die Mailboxen, rechts der Mailserver für den E-Mail-Versand.")

<!-- keywords: Voicemail, Mailbox, AB, Sprachbox, Nachricht hinterlassen, Sprachnachricht, Anrufbeantworter abhören -->

## Mailbox anlegen {#anlegen}

**Neuer Anrufbeantworter** öffnet den Dialog:

![Mailbox bearbeiten](img/de-mailbox-dialog.webp "Eine Mailbox gehört zu einer Nebenstelle oder hat eine eigene Nummer.")

| Feld | Bedeutung |
|---|---|
| **Gehört zu** | Eine **Nebenstelle**: Die Mailbox hebt bei dieser Nebenstelle ab und nutzt ihre Nummer. Oder **Eigene Mailbox mit eigener Nummer**: eine eigenständige Mailbox, direkt anrufbar. |
| **Nummer** | Nur bei eigener Nummer: 2 bis 6 Ziffern. |
| **Name** | Erscheint in Listen und in der E-Mail. |
| **E-Mail** | Neue Nachrichten gehen an diese Adresse. Leer = kein Versand. |
| **Aufnahme an die E-Mail hängen** | Die Nachricht kommt als WAV-Datei mit. |
| **Nach dem E-Mail-Versand löschen** | Die Nachricht bleibt nicht in der Anlage. Nur sinnvoll, wenn die E-Mail zuverlässig ankommt. |
| **Begrüßung** | Eigene Ansage aus [Ansagen & Musik](audio) oder die Standardansage: „Der Teilnehmer ist zurzeit nicht erreichbar. Bitte hinterlassen Sie nach dem Signalton eine Nachricht …“ Die Begrüßung lässt sich auch am Telefon aufnehmen. |
| **Maximale Länge (s)** | Längste Nachricht in Sekunden. |
| **PIN für *97** | 4 bis 12 Ziffern zum Abhören am Telefon. Leer lassen ändert eine bestehende PIN nicht. |
| **Eingeschaltet (nimmt an, wenn niemand abnimmt)** | Ausgeschaltet nimmt die Mailbox keine Nachrichten an. |

## Wann hebt die Mailbox ab? {#wann}
<!-- keywords: nach Sekunden, Klingeldauer, besetzt, offline -->

- **Mailbox einer Nebenstelle:** Wenn ein Anruf direkt an die Nebenstelle nicht angenommen wird und keine [Weiterleitung](extensions#weiterleiten) greift. Sie hebt nach der Zeit bei „Keine Antwort nach“ ab (Standard 20 Sekunden), sofort bei besetzt, „Nicht stören“ oder wenn kein Telefon angemeldet ist.
- **Mailbox mit eigener Nummer:** Sobald sie angerufen wird, intern über ihre Nummer oder als Ziel einer Route, Kette, Warteschlange (Überlauf), eines Sprachmenüs oder einer Zeitregel.

Der Anrufer hört die Begrüßung (mit einer beliebigen Taste kann er sie überspringen), dann einen Signalton, und spricht. Mit [[#]] oder Auflegen beendet er die Aufnahme. Nach 10 Sekunden Stille oder bei Erreichen der maximalen Länge endet sie von selbst. Nachrichten unter einer Sekunde werden nicht gespeichert.

## Nachrichten im Browser {#nachrichten}

Die Liste **Nachrichten** zeigt alle Nachrichten, neue fett und zuerst. Zu jeder siehst du Anrufer (Name aus dem [Telefonbuch](phonebook), wenn bekannt), Mailbox, Zeit, Länge und ob sie per E-Mail verschickt wurde.

- ▶ spielt die Nachricht direkt im Browser ab.
- **Gehört / Ungehört** ändert den Status. Das schaltet auch die Nachrichtenlampe am Telefon.
- ✕ löscht die Nachricht nach einer Rückfrage.

## Abhören am Telefon (*97) {#abhoeren}
<!-- keywords: *97, abhören, PIN, Begrüßung aufnehmen, Fernabfrage -->

| Wählen | Wirkung |
|---|---|
| `*97` | eigene Mailbox (die der eigenen Nebenstelle) |
| `*97800` | Mailbox 800 abhören (PIN nötig) |

1. Hat die Mailbox eine PIN, fragt die Anlage danach. Die PIN mit [[#]] abschließen. Für fremde Mailboxen ist die PIN immer nötig.
2. Die Anlage sagt, wie viele neue Nachrichten da sind. Dann:
   - [[1]] Nachrichten abhören
   - [[2]] eigene Begrüßung aufnehmen
3. Beim Abhören, nach jeder Nachricht: [[1]] wiederholen, [[7]] löschen, [[9]] nächste Nachricht.
4. Beim Aufnehmen der Begrüßung: nach dem Ton sprechen, mit [[#]] beenden, dann [[1]] anhören, [[2]] speichern, [[3]] neu aufnehmen.

> [!WARNING]
> Dreimal eine falsche PIN sperrt die Adresse eine Weile, siehe [Sicherheit](security). Das schützt vor dem Ausprobieren von PINs.

## Nachrichtenlampe (MWI) {#lampe}

Gibt es ungehörte Nachrichten, leuchtet am Telefon der Nebenstelle die Nachrichtenlampe, und viele Telefone zeigen die Anzahl. Die Nachrichtentaste am Yealink wählt automatisch `*97`.

## Mailserver für E-Mails {#mailserver}
<!-- keywords: SMTP, E-Mail Versand, Mailserver, Test-E-Mail, STARTTLS, Gmail, Office 365 -->

Damit Nachrichten per E-Mail kommen, braucht die Anlage einen Mailserver (SMTP). Trage ihn rechts auf der Seite ein:

| Feld | Beispiel |
|---|---|
| **Mailserver** | `smtp.example.com` |
| **Port** | 587 (STARTTLS), 465 (TLS) oder 25 (unverschlüsselt) |
| **Verschlüsselung** | STARTTLS, TLS oder unverschlüsselt |
| **Benutzer / Passwort** | Zugang zum Postfach, das sendet. Ein gespeichertes Passwort wird nicht angezeigt; leer lassen behält es. |
| **Absender** | Adresse, die als Absender erscheint, zum Beispiel `capypbx@example.com` |

**Test-E-Mail** schickt eine Probe-Mail an eine Adresse deiner Wahl. Kommt sie nicht an, steht der Grund in der Fehlermeldung und im [Protokoll](logs).

> [!TIP]
> Viele Anbieter (zum Beispiel Microsoft 365 oder Gmail) verlangen für Programme ein eigenes App-Passwort statt des normalen Passworts.
