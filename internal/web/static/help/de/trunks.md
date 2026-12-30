# Trunks (Telefonanbieter)

Ein Trunk ist dein SIP-Zugang bei einem Telefonanbieter, zum Beispiel bei der Telekom, sipgate oder einem anderen Provider. Die Anlage meldet sich dort an und führt darüber alle Gespräche nach draußen und von draußen. Du kannst mehrere Trunks haben, zum Beispiel einen Hauptanschluss und einen günstigen Zweitanbieter.

![Trunks & Routing](img/de-trunks.webp "Oben die Trunks mit Status, darunter die ausgehenden und eingehenden Routen.")

<!-- keywords: Provider, Anbieter, SIP-Trunk, Amtsleitung, Telekom, sipgate, Anschluss, Leitung, Registrar -->

## Trunk anlegen {#anlegen}

1. Suche im Kundenportal deines Anbieters die **SIP-Zugangsdaten** (oft „SIP-Daten“, „Zugangsdaten für Telefonanlage“ oder „Fremd-TK-Anlage“ genannt).
2. Öffne **Trunks & Routing → Neuer Trunk** und trage sie ein.
3. **Speichern.** Die Anlage meldet sich sofort an. Der Status springt auf **Registriert** (grün) oder **Fehler** (rot, mit der Antwort des Anbieters).
4. Lege danach mindestens eine [ausgehende und eine eingehende Route](routing) an.

![Trunk bearbeiten](img/de-trunk-dialog.webp "Die Zugangsdaten des Anbieters und das Rufnummernformat.")

## Die Felder {#felder}

### Verbindung {#verbindung}

| Feld | Bedeutung |
|---|---|
| **Name** | Frei wählbar, zum Beispiel „Telekom“. |
| **Server (Registrar)** | Adresse des Anbieters, zum Beispiel `tel.t-online.de` oder `sipgate.de`. |
| **Port** | Meist 5060, bei TLS meist 5061. |
| **Transport** | UDP (Standard bei den meisten Anbietern), TCP oder TLS (verschlüsselt). |
| **Domain** | Nur falls der Anbieter eine eigene Domain für die Anmeldung nennt. Leer = wie Server. |
| **Benutzername** | Oft die Rufnummer (zum Beispiel `4930123456` oder `030123456`) oder eine SIP-ID (`1234567e0`). |
| **Anmeldename** | Nur falls der Anbieter einen abweichenden Namen für die Anmeldung nennt (Auth-User), bei der Telekom zum Beispiel die E-Mail-Adresse. |
| **Passwort** | Das SIP-Passwort. Beim Bearbeiten leer lassen, um es nicht zu ändern. |
| **Beim Provider registrieren** | Normalerweise an. Aus nur bei Anbietern, die die Anlage über ihre feste IP-Adresse erkennen (Status dann „Ohne Registrierung“). |
| **Registrierung erneuern (Sekunden)** | Wie oft die Anmeldung erneuert wird, Standard 600. |
| **Max. Gespräche** | Wie viele Gespräche gleichzeitig über diesen Trunk laufen dürfen. 0 = unbegrenzt. Bei mehr Anrufen ist der Trunk „besetzt“. |
| **Aktiv** | Aus: Der Trunk meldet sich ab und wird nicht benutzt. |

### Rufnummern {#rufnummern}
<!-- keywords: Rufnummernformat, E.164, +49, Landesvorwahl, Ortsvorwahl, Stammnummer, Durchwahl, Anlagenanschluss, DDI, DID -->

| Feld | Bedeutung |
|---|---|
| **Stammnummer** | Nur bei einem **Anlagenanschluss** mit Durchwahlen: die Nummer ohne Durchwahl, zum Beispiel `+49 30 123456`. Dann klingelt `…123456-25` automatisch bei Nebenstelle 25 (siehe [Routing](routing#durchwahl)). |
| **Rufnummer nach außen** | Die Nummer, die Angerufene sehen, wenn die Nebenstelle keine eigene hat. |
| **Landesvorwahl** | Zum Beispiel `49` für Deutschland, `43` Österreich, `41` Schweiz. |
| **Ortsvorwahl ohne 0** | Zum Beispiel `30` für Berlin. Damit gehen Ortsgespräche auch ohne Vorwahl. |
| **Rufnummernformat zum Provider** | In welcher Form der Anbieter Zielnummern erwartet: `+4930123456`, `4930123456` oder `030123456`. Die Anlage rechnet jede gewählte Nummer um. Im Zweifel `+49…`. |
| **Amtsholung für Rückruf** | Wird vor eingehende Nummern gesetzt, meist `0`. So steht in Anruflisten der Telefone `00301234567`, und ein Rückruf aus der Liste funktioniert mit einem Tastendruck. |

## Der Status {#status}
<!-- keywords: registriert, Fehler, 401, 403, Registrierung fehlgeschlagen, Trunk rot -->

| Status | Bedeutung |
|---|---|
| **Registriert** (grün) | Alles in Ordnung, die Anmeldung gilt. |
| **Meldet sich an** | Die Anlage versucht es gerade. |
| **Fehler** (rot) | Der Anbieter hat abgelehnt oder ist nicht erreichbar. Darunter steht seine Antwort, zum Beispiel „401 Unauthorized“ (Benutzername oder Passwort falsch) oder „403 Forbidden“. Die Anlage versucht es in Abständen weiter. |
| **Ohne Registrierung** | „Beim Provider registrieren“ ist aus. |
| **Abgeschaltet** | Der Trunk ist nicht aktiv. |

In der Spalte **Gespräche** steht, wie viele Gespräche gerade laufen und wie viele erlaubt sind.

**Testen** meldet den Trunk sofort neu an und zeigt das Ergebnis.

## Anbieter-Beispiele {#anbieter}
<!-- keywords: Telekom, sipgate, CompanyFlex, DeutschlandLAN, MagentaZuhause, 1&1, Vodafone, easybell, Placetel -->

Die Angaben sind Beispiele, wo man suchen muss. Verbindlich ist immer das Kundenportal des Anbieters.

| Anbieter | Server | Benutzername | Hinweise |
|---|---|---|---|
| sipgate basic / team | `sipgate.de` | SIP-ID, zum Beispiel `1234567e0` | SIP-ID und Passwort stehen im Web-Portal |
| sipgate trunking | `sipconnect.sipgate.de` | Trunk-ID aus dem Portal | Stammnummer eintragen |
| Telekom (privat, DeutschlandLAN) | `tel.t-online.de` | Rufnummer mit Vorwahl | Anmeldename = Telekom-Login (E-Mail) |
| Telekom CompanyFlex | laut Geschäftskundenportal | laut Portal | verlangt teils TLS |
| andere | laut Anbieter | laut Anbieter | Stichworte: „SIP-Daten“, „SIP-Zugangsdaten“, „TK-Anlage“ |

## Wichtig für den Router {#router}
<!-- keywords: SIP ALG, Router, Fritzbox, Portweiterleitung, NAT, kein Ton, einseitig -->

- Schalte **SIP ALG** (oft „SIP-Helper“) im Router aus. Es verfälscht SIP-Nachrichten und ist die häufigste Ursache für Probleme.
- Gespräche kommen zustande, aber man **hört nichts**: Der Router muss die Sprachdaten (UDP 10000 bis 10999) durchlassen, und hinter NAT gehört die öffentliche IP unter [Einstellungen → System](settings#netzwerk).
- Eingehende Anrufe nimmt die Anlage nur von den IP-Adressen des Anbieters an. Sie merkt sich die Adressen aus dem DNS und der Anmeldung.

## Trunk löschen {#loeschen}

**Löschen** entfernt den Trunk und alle ausgehenden Routen, die ihn verwenden.
