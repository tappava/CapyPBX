# API-Schlüssel und Schnittstelle

Alles, was die Weboberfläche kann, geht auch über eine REST-Schnittstelle (API). Die Oberfläche selbst benutzt genau diese API. Damit können andere Programme die Anlage steuern oder auslesen: ein CRM, das bei einem Anruf den Kunden anzeigt, ein Skript, das Nebenstellen anlegt, oder eine Wandanzeige mit den Wartenden in der Warteschlange. Für KI-Programme wie Claude Code oder Codex gibt es einen eigenen Zugang mit eigenen Schlüsseln, siehe [KI-Agenten](agents).

![Einstellungen, Reiter API-Schlüssel](img/de-settings-keys.webp "API-Schlüssel mit Rechten und letzter Benutzung.")

<!-- keywords: API, REST, Schnittstelle, Integration, CRM, Programm, Skript, Token, Bearer, OpenAPI, Swagger, WebSocket, Ereignisse, Webhook, Automatisierung -->

## Einen Schlüssel anlegen {#anlegen}

1. **Einstellungen → API-Schlüssel → Neuer Schlüssel**.
2. Gib einen **Namen** ein, an dem du später erkennst, wer ihn benutzt, zum Beispiel „CRM-Anbindung“.
3. Wähle die **Rechte**, so wenig wie möglich:

| Recht | Erlaubt |
|---|---|
| **Lesen** (`read`) | Alles lesen: Nebenstellen, Anrufliste, laufende Gespräche, Status, Telefonbuch … |
| **Gespräche steuern** (`calls`) | Gespräche beenden, Agenten an- und abmelden, Nachrichten anhören und löschen |
| **Alles ändern** (`admin`) | Alles, auch Einstellungen und Benutzer |

4. **Speichern.** Der Schlüssel wird jetzt **ein einziges Mal** angezeigt. Kopiere ihn sofort in das andere Programm. Die Anlage speichert nur einen Fingerabdruck davon und kann ihn später nicht mehr zeigen.

Die Liste zeigt zu jedem Schlüssel die Rechte, wann er erstellt und wann er **zuletzt benutzt** wurde.

## Schlüssel widerrufen {#widerrufen}

**Widerrufen** macht einen Schlüssel sofort ungültig. Das Programm, das ihn benutzt, bekommt danach keinen Zugriff mehr. Hast du einen Schlüssel verloren oder ein Programm wird nicht mehr gebraucht, widerrufe ihn. Ungültige Schlüssel zählen als Fehlversuche, zu viele davon sperren die IP-Adresse (siehe [Sicherheit](security)).

## Die API benutzen {#benutzen}
<!-- keywords: curl, Authorization, Header, Beispiel, Doku, Dokumentation -->

Der Schlüssel kommt in jede Anfrage als Header:

```
curl.exe -H "Authorization: Bearer tfa_xxxx_yyyy" http://localhost:8080/api/v1/extensions
```

- **API-Doku öffnen** (oder `http://<anlage>:8080/api/docs`) zeigt die interaktive Dokumentation aller Funktionen mit Beispielen. Dort kannst du Anfragen direkt ausprobieren.
- Die maschinenlesbare Beschreibung (OpenAPI 3.1) liegt unter `/api/openapi.json`. Damit lassen sich fertige Client-Bibliotheken für C#, Java, Python usw. erzeugen. Ohne laufende Anlage gibt `capypbx.exe openapi` sie aus.
- Alle Adressen beginnen mit `/api/v1`. Innerhalb dieser Version bleibt die API kompatibel.
- Fehler kommen als JSON mit einer Meldung in der Sprache aus dem Header `Accept-Language`.

Einige nützliche Adressen:

| Anfrage | Liefert |
|---|---|
| `GET /api/v1/extensions` | Nebenstellen mit Live-Status |
| `GET /api/v1/calls` | Laufende Gespräche |
| `GET /api/v1/call-records` | Anrufliste |
| `GET /api/v1/queues/{id}/live` | Wartende Anrufer und Agenten einer Warteschlange |
| `GET /api/v1/contacts` | Telefonbuch |
| `GET /api/v1/system/info` | Name und Version der Anlage |

## Live-Ereignisse {#ereignisse}
<!-- keywords: WebSocket, Events, Push, Echtzeit, Anruf erkennen, Popup -->

Statt ständig nachzufragen, kann ein Programm Ereignisse live über einen WebSocket empfangen:

```
ws://<anlage>:8080/api/v1/events?api_key=tfa_xxxx_yyyy&types=call.*,extension.status
```

Jede Nachricht hat die Form `{seq, type, time, data}`. Wichtige Typen sind `call.ringing`, `call.answered` und `call.ended` (für Anruf-Popups im CRM), `extension.status` (Telefon an-/abgemeldet, besetzt), `queue.status`, `voicemail.new` und `trunk.status`. Mit `types` filterst du, was ankommen soll; `.*` steht für beliebige Endungen.
