# KI-Agenten

KI-Programme wie **Claude Code**, **Claude Desktop**, **Codex** oder **VS Code** können die Anlage im lokalen Netzwerk abfragen und auf Wunsch bedienen. Du fragst dann zum Beispiel: „Wer hat heute angerufen und niemanden erreicht?“ oder sagst: „Leite die 101 bis morgen auf Bob um.“

<!-- keywords: KI, AI, Agent, MCP, Claude, Claude Code, Claude Desktop, Codex, ChatGPT, Copilot, VS Code, Model Context Protocol, Freigabe, Assistent -->

> Der Zugang ist **ausgeschaltet**, bis du ihn einschaltest, und funktioniert **nur im lokalen Netzwerk**. Anfragen aus dem Internet, über einen Proxy oder über einen Tunnel lehnt die Anlage immer ab. Cloud-Dienste können sie nicht erreichen.

![Einstellungen, Reiter KI-Agenten](img/de-settings-agents.webp "Oben ein Vorschlag, der auf Freigabe wartet, darunter die Agenten und das Protokoll ihrer Änderungen.")

## Was du fragen kannst {#beispiele}
<!-- keywords: Beispiele, Fragen, Prompt, Ideen, Anwendung -->

Schreib in deinen eigenen Worten. Der Agent sucht sich die passenden Werkzeuge der Anlage selbst aus.

| Du schreibst zum Beispiel | Nötige Stufe |
|---|---|
| „Wer hat heute angerufen und niemanden erreicht?“ | Lesen |
| „Welche Telefone sind gerade nicht angemeldet?“ | Lesen |
| „Wie viele Anrufer warten im Support, und wer ist angemeldet?“ | Lesen |
| „Schalte bei der 104 Nicht stören ein.“ | Harmlose Änderungen |
| „Leite die 101 auf die 102 um, wenn niemand abhebt.“ | Harmlose Änderungen |
| „Sperr die Nummer, die gerade dreimal angerufen hat.“ | Harmlose Änderungen |
| „Lege die Nebenstelle 107 für Greta Lang an.“ | Mit Freigabe |
| „Leg bei allen im Vertrieb Taste 5 auf die 101.“ | Mit Freigabe |

## Einschalten und ein Programm verbinden {#verbinden}
<!-- keywords: einrichten, einschalten, verbinden, Schlüssel, Erweiterung, mcpb, MCP-Server, Adresse -->

Die Anlage ist selbst der MCP-Server, du musst nichts zusätzlich installieren. Seine Adresse steht auf derselben Seite, zum Beispiel `http://192.168.1.5:8080/mcp`.

1. Öffne **Einstellungen → KI-Agenten**, setze den Haken bei **Zugang für KI-Agenten einschalten** und speichere.
2. **Neuer Agent**: Gib einen Namen ein, an dem du das Programm erkennst, und wähle, was es darf.
3. Der Schlüssel erscheint **ein einziges Mal**, zusammen mit den fertigen Befehlen für Claude Code, Codex und VS Code. Kopiere den passenden in das Programm.
4. Probiere es aus: Frag das Programm „Welche Nebenstellen gibt es?“. In der Liste der Agenten siehst du danach, wann der Schlüssel zuletzt benutzt wurde.

![Schlüssel und fertige Befehle](img/de-agent-key.webp "Der Schlüssel erscheint nur einmal, die Befehle darunter enthalten ihn schon.")

**Claude Desktop** braucht eine kleine Erweiterung: Lade sie auf derselben Seite herunter, öffne sie in Claude Desktop unter **Einstellungen → Erweiterungen** und trage Adresse und Schlüssel ein. Die Erweiterung läuft auf dem Betriebssystem der Anlage. Benutzt du auf deinem PC ein anderes, erzeuge sie dort mit der passenden CapyPBX-Datei: `capypbx mcp-bundle`.

Programme, die nur lokale Befehle starten können, benutzen `capypbx mcp`. Adresse und Schlüssel stehen in den Umgebungsvariablen `TFA_MCP_URL` und `TFA_MCP_KEY`.

## Was ein Agent darf {#rechte}

| Stufe | Erlaubt |
|---|---|
| **Lesen** (immer) | Anrufliste, laufende Gespräche, Nebenstellen, Telefone, Tagesstatistik, Warteschlangen, Telefonbuch, Sperrliste, Konferenzräume |
| **Harmlose Änderungen** | Nicht stören, Rufnummer unterdrücken, Umleitungen auf interne Nummern und Telefonbucheinträge, einzelne Nummern sperren und entsperren, Konferenzraum anlegen |
| **Mit Freigabe** | Nebenstelle anlegen, umbenennen oder löschen, Telefonvorlage zuweisen, Tasten belegen, auf andere externe Nummern umleiten, Konferenzraum löschen |

Passwörter, PINs, Rufnummernanschlüsse, Routen, Benutzer, Rechte, Netzwerk, Datensicherungen, Aufnahmen und Protokolle sind für Agenten **nie** erreichbar. Eine PIN sieht ein Agent nur in dem Moment, in dem er selbst einen Konferenzraum anlegt.

Gib jedem Programm einen eigenen Agenten. Dann siehst du im Protokoll, wer was geändert hat, und kannst einen einzelnen Zugang sperren, ohne die anderen zu stören. Die Rechte änderst du jederzeit über **Bearbeiten**, **Widerrufen** macht den Schlüssel sofort ungültig.

## Freigeben {#freigeben}

Bittet ein Agent um eine Freigabe, erscheint in der Oberfläche ein Hinweis. Unter **Einstellungen → KI-Agenten** steht dann, was sich ändern soll, mit altem und neuem Wert. Erst mit **Freigeben** passiert es. Nach **15 Minuten** verfällt der Vorschlag.

## Nachsehen und zurücknehmen {#protokoll}

**Was Agenten geändert haben** zeigt alle Änderungen. **Rückgängig** stellt den alten Wert wieder her, solange inzwischen niemand etwas anderes eingestellt hat. Gelöschte Nebenstellen und Konferenzräume lassen sich nicht zurückholen.

Ein Agent darf höchstens **20 Änderungen pro Stunde** machen. Den Wert kannst du ändern.

## Datenschutz {#datenschutz}

Der Agent gibt weiter, was er liest: Bei Claude Code oder Codex gehen Namen und Rufnummern aus den Antworten an den Anbieter der KI. Mit **Letzte Ziffern externer Rufnummern verbergen** bekommt der Agent nur gekürzte Nummern. Umleiten und Sperren geht dann über den Telefonbucheintrag oder den Anruf.

Namen, die Anrufer mitschicken, könnten versuchen, einem Agenten Anweisungen zu geben. Die Anlage kürzt sie und kennzeichnet sie als fremden Text. Gib einem Agenten trotzdem nur die Rechte, die er braucht.

## Es klappt nicht {#fehler}

- **404**: Der Zugang ist ausgeschaltet.
- **401**: Der Schlüssel ist falsch oder der Agent wurde entfernt. Zu viele falsche Versuche sperren die IP-Adresse (siehe [Sicherheit](security)).
- **403**: Die Anfrage kam nicht direkt aus dem lokalen Netzwerk. Benutze die IP-Adresse der Anlage statt eines öffentlichen Namens und nimm die Anlage im Programm vom Proxy aus.
- Werkzeuge fehlen: Nach einer Änderung der Rechte muss sich das Programm neu verbinden.
