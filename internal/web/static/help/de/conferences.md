# Konferenzräume

In einem Konferenzraum sprechen beliebig viele Anrufer miteinander. Jeder Raum hat eine eigene interne Nummer, zum Beispiel `850`. Wer sie wählt, ist im Raum: Kollegen am Tischtelefon genauso wie externe Anrufer, die über eine [eingehende Route](routing#eingehend) oder ein [Sprachmenü](ivr) dorthin kommen.

<!-- keywords: Konferenz, Telefonkonferenz, Konferenzschaltung, Besprechung, Meeting, Raum, PIN, Moderator, Leitung, stumm -->

## Raum anlegen {#anlegen}

**Neuer Konferenzraum** öffnet den Dialog:

| Feld | Bedeutung |
|---|---|
| **Name** | Zum Beispiel „Teambesprechung“. |
| **Nummer** | Interne Nummer, zum Beispiel `850`. Sie darf keiner Nebenstelle, Gruppe oder anderen Funktion gehören. |
| **PIN für Teilnehmer** | Nur wer die PIN kennt, kommt hinein. Leer = jeder, der die Nummer wählt. |
| **PIN für die Leitung** | Wer diese PIN eingibt, ist Leitung (Moderator). Leer = der Raum hat keine Leitung. |
| **Höchstens Teilnehmer** | Ist der Raum voll, hört der nächste Anrufer „Der Konferenzraum ist voll“. |
| **Beim Betreten die Anzahl der Teilnehmer ansagen** | Beim Betreten sagt die Anlage, wie viele Teilnehmer schon da sind. |
| **Teilnehmer hören Musik, bis die Leitung da ist** | Die Konferenz beginnt erst, wenn jemand mit der Leitungs-PIN dazukommt. Vorher hören die Teilnehmer Wartemusik. |
| **Konferenz endet, wenn die Leitung auflegt** | Legt die letzte Leitung auf, hören alle anderen „Die Konferenz ist beendet“ und werden getrennt. |

Die beiden letzten Optionen gibt es nur mit einer Leitungs-PIN.

## Teilnehmen {#teilnehmen}

1. Die Nummer des Raums wählen.
2. Hat der Raum eine PIN: nach der Ansage die PIN eingeben und mit [[#]] abschließen. Drei Versuche, dann legt die Anlage auf.
3. Der erste Teilnehmer hört „Sie sind der erste Teilnehmer der Konferenz“. Alle anderen hören auf Wunsch die Anzahl der Teilnehmer.

Ein kurzer hoher Ton zeigt an, dass jemand dazukommt, ein tieferer, dass jemand geht.

### Tasten im Raum {#tasten}

| Taste | Funktion |
|---|---|
| [[*]] [[6]] | sich selbst stumm schalten bzw. wieder laut |
| [[#]] | Anzahl der Teilnehmer ansagen |

## Laufende Konferenzen {#live}

Die Seite **Konferenzen** zeigt jeden Raum mit allen Teilnehmern, ob sie Leitung sind, seit wann sie dabei sind und ob sie stumm geschaltet sind. Die Liste aktualisiert sich von selbst.

- **Stumm schalten / Laut schalten:** Der Teilnehmer hört weiter alles, die anderen hören ihn nicht mehr. Praktisch bei Hintergrundlärm.
- **Entfernen:** Das Gespräch dieses Teilnehmers wird beendet.

Beides dürfen Benutzer mit der Rolle Administrator oder Bediener. Räume anlegen, ändern und löschen dürfen nur Administratoren.

## Tipps {#tipps}

- Externe Teilnehmer erreichen den Raum über eine eingehende Rufnummer: Lege eine [eingehende Route](routing#eingehend) auf ein [Sprachmenü](ivr) und belege dort eine Taste mit der Aktion „Externe Nummer“ und der Raumnummer als Ziel.
- Eine [Leuchttaste](linekeys#typen) mit der Raumnummer leuchtet, solange jemand im Raum ist.
- Die Anlage mischt die Stimmen in HD-Qualität (16 kHz). Teilnehmer mit G.711 klingen wie gewohnt, mit G.722 in HD.
