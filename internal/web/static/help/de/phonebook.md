# Telefonbuch

Das Telefonbuch ist für alle gemeinsam. Die Kontakte erscheinen auf allen Telefonen im Verzeichnis, bei eingehenden Anrufen steht statt der Nummer der Name, jeder Kontakt kann eine Kurzwahl bekommen, und wichtige Anrufer lassen sich als VIP direkt zu einer bestimmten Person leiten.

![Telefonbuch](img/de-phonebook.webp "Kontakte mit Kategorie, Rufnummern und Kurzwahl. Oben Suche, Kategoriefilter, Import und Export.")

<!-- keywords: Kontakte, Adressbuch, Verzeichnis, Namensanzeige, Anruferkennung, CSV, vCard, Outlook, Import, Export, Kurzwahl, VIP -->

## Kontakte anlegen {#anlegen}

**Neuer Kontakt** öffnet den Dialog:

![Kontakt bearbeiten](img/de-contact-dialog.webp "Ein Kontakt mit bis zu drei Nummern, Kurzwahl und VIP-Weiterleitung.")

| Feld | Bedeutung |
|---|---|
| **Name** | Pflichtfeld, zum Beispiel die Person oder „Zentrale“. |
| **Firma** | Optional, wird zusätzlich angezeigt. |
| **Telefon**, **Mobil**, **Weitere** | Bis zu drei Nummern, mindestens eine. Schreibweise egal: `030 1234567`, `+49 30 1234567` und `0049301234567` werden erkannt. |
| **E-Mail** | Nur zur Information. |
| **Kategorie** | Zum Beispiel „Kunde“ oder „Lieferant“. Danach lässt sich filtern. |
| **Kurzwahl** | 1 bis 3 Ziffern, siehe unten. |
| **VIP: Anrufe direkt zu** | Siehe [VIP-Weiterleitung](#vip). |

## Suchen und filtern {#suchen}

Das Suchfeld findet Kontakte nach Name, Firma oder Nummer. Daneben filterst du nach **Kategorie**.

## Namensanzeige bei Anrufen {#namensanzeige}

Ruft eine Nummer aus dem Telefonbuch an, zeigt das Telefon den Namen des Kontakts. Auch in der Anrufliste, den letzten Anrufen einer Nebenstelle und bei Anrufbeantworter-Nachrichten steht der Name.

## Kurzwahl {#kurzwahl}
<!-- keywords: Kurzwahl, *0, Zielwahl -->

Hat ein Kontakt eine Kurzwahl, zum Beispiel `12`, wählt man an jedem Telefon `*0` und die Kurzwahl, also `*012`. Die Anlage wählt dann die erste Nummer des Kontakts nach draußen. Jede Kurzwahl gibt es nur einmal.

## VIP-Weiterleitung {#vip}
<!-- keywords: VIP, Chef, wichtiger Kunde, direkt durchstellen, bevorzugt -->

Bei **VIP: Anrufe direkt zu** wählst du ein Ziel: eine Nebenstelle, Gruppe, Kette, Warteschlange, ein Sprachmenü, einen Anrufbeantworter oder eine **Externe Rufnummer**. Ruft dieser Kontakt von draußen an, umgeht sein Anruf die normalen eingehenden Routen (samt deren Zeitregeln) und geht direkt dorthin. Beispiel: Der wichtigste Kunde landet immer direkt bei seinem Betreuer, ohne Sprachmenü.

## Importieren {#import}
<!-- keywords: importieren, CSV, vCard, vcf, Outlook, Google Kontakte, Excel -->

**Importieren** liest eine Datei ein:

- **CSV** mit Komma oder Semikolon als Trenner, zum Beispiel aus Outlook, Excel oder Google Kontakte. Die erste Zeile muss die Spaltennamen enthalten. Erkannt werden deutsche und englische Namen, etwa „Name“, „Vorname“/„Nachname“, „Firma“, „Telefon geschäftlich“, „Mobiltelefon“, „Telefon privat“, „E-Mail-Adresse“, „Kategorie“, „Kurzwahl“.
- **vCard** (`.vcf`) mit einem oder vielen Kontakten.

Danach fragt die Anlage, ob die vorhandenen Kontakte vorher gelöscht werden sollen (**OK**) oder die neuen hinzukommen (**Abbrechen**). Zum Schluss steht da, wie viele importiert und wie viele übersprungen wurden (zum Beispiel Einträge ohne Nummer).

## Exportieren {#export}

**CSV exportieren** und **vCard exportieren** laden das ganze Telefonbuch herunter, zum Beispiel als Sicherung oder für das Handy.

## Auf den Telefonen {#telefone}

Eingerichtete Yealink-Telefone zeigen das Telefonbuch unter *Verzeichnis → CapyPBX* (Fernes Telefonbuch). Es wird regelmäßig neu geladen. Externe Nummern bekommen beim Wählen aus dem Verzeichnis automatisch die Amtsholung vorangestellt (einstellbar unter [Telefone → Einstellungen](phones#einstellungen)).
