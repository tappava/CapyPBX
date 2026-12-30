# Routing: ausgehend und eingehend

Routen bestimmen, welcher Trunk für einen Anruf nach draußen benutzt wird (ausgehend) und wo ein Anruf von draußen klingelt (eingehend). Beide stehen auf der Seite **Trunks & Routing** unter den Trunks.

<!-- keywords: Route, Wählregel, Rufnummernplan, Dialplan, Amtsholung, Vorwahl, eingehende Anrufe, Zielrufnummer -->

## Ausgehende Routen {#ausgehend}
<!-- keywords: Amt, 0 vorwählen, Amtsholung, Präfix, Least Cost Routing, Ersatz-Trunk, Fallback -->

Eine ausgehende Route sagt: „Beginnt eine gewählte Nummer mit dieser **Vorwahl**, nimm diesen **Trunk**.“ Üblich ist die `0` als Amtsholung.

![Ausgehende Route bearbeiten](img/de-outbound-dialog.webp "Vorwahl 0 auf den Trunk, die 0 wird vor dem Weiterwählen entfernt.")

| Feld | Bedeutung |
|---|---|
| **Name** | Zum Beispiel „Amt“. |
| **Vorwahl** | Was vor der Nummer gewählt wird, zum Beispiel `0`. Du kannst auch längere Vorwahlen nutzen, etwa `0049` oder `9`. |
| **Trunk** | Der Trunk für diese Route. |
| **Ersatz-Trunk** | Wird genommen, wenn der erste Trunk nicht verfügbar ist (Fehler, abgeschaltet oder alle Leitungen belegt). |
| **Vorwahl vor dem Weiterwählen entfernen** | Meist an: Aus `0 030 1234567` wird `030 1234567`, umgerechnet in das Format des Anbieters. |
| **Aktiv** | Aus: Die Route wird ignoriert. |

So wird gewählt:

- Passen mehrere Routen, gewinnt die **längste Vorwahl**. So kann `00` (Ausland) über einen anderen Trunk gehen als `0`.
- Die [Wahlberechtigungen](extensions#berechtigungen) der Nebenstelle werden geprüft. Darf sie die Nummer nicht anrufen, wird der Anruf abgelehnt.
- Die angezeigte Nummer ist die **Rufnummer nach außen** der Nebenstelle oder, wenn sie keine hat, die des Trunks.
- **Notrufe 110 und 112** gehen immer, auch ohne Amtsholung und ohne Berechtigung, über die erste aktive Route.

> [!TIP]
> Aus dem Telefonbuch der Telefone wählst du ohne Amtsholung: Die Anlage stellt sie externen Nummern dort automatisch voran (siehe [Telefone](phones#einstellungen)). Rückrufe aus der Anrufliste klappen, wenn beim Trunk die „Amtsholung für Rückruf“ eingetragen ist.

## Eingehende Routen {#eingehend}
<!-- keywords: Anruf von außen, Hauptnummer, Zielnummer, Rufnummer zuordnen, wo klingelt -->

Eine eingehende Route sagt: „Ein Anruf auf diese **Rufnummer** geht an dieses **Ziel**.“

![Eingehende Route bearbeiten](img/de-inbound-dialog.webp "Alle übrigen Anrufe (*) gehen ins Hauptmenü, außerhalb der Bürozeiten auf den Anrufbeantworter.")

| Feld | Bedeutung |
|---|---|
| **Name** | Zum Beispiel „Zentrale“. |
| **Rufnummer** | Welche angerufene Nummer passt: die **volle Nummer** (`+49 30 1234567`, `030 1234567`), bei einem Anlagenanschluss nur die **Durchwahl** (`50`) oder `*` für **alle übrigen**. |
| **Nur für Trunk** | Gilt die Route nur für Anrufe über einen bestimmten Trunk? Standard: alle Trunks. |
| **Ziel** | Nebenstelle, Gruppe, Anrufkette, Warteschlange, Sprachmenü oder Anrufbeantworter. |
| **Zeitplan** und **Außerhalb der Zeiten** | Optional: Ist der [Zeitplan](timectl#zeitplaene) geschlossen, geht der Anruf an das zweite Ziel, zum Beispiel den Anrufbeantworter. |
| **Aktiv** | Aus: Die Route wird ignoriert. |

### Welche Route gewinnt? {#reihenfolge}

1. Eine Route mit genau dieser **vollen Nummer**.
2. Eine Route mit der passenden **Durchwahl** zur Stammnummer des Trunks.
3. Die Route `*` (alle übrigen).

Gibt es mehrere gleich gute, gewinnt die, die auf den Trunk beschränkt ist, über den der Anruf kam. Danach greifen noch die [Zeitregeln](timectl#regeln) der Route, und ganz vorne die [VIP-Weiterleitung](phonebook#vip) aus dem Telefonbuch.

### Durchwahlen ohne eigene Route {#durchwahl}
<!-- keywords: Durchwahl, Anlagenanschluss, DID, Stammnummer, -25 -->

Hat der Trunk eine **Stammnummer** und passt keine Route, klingelt automatisch die interne Nummer mit derselben Durchwahl: Ein Anruf auf `+49 30 123456-25` landet bei Nebenstelle 25, `-600` bei der Gruppe 600. Gibt es die Nummer intern nicht, wird der Anruf abgewiesen.

> [!WARNING]
> Eine Route mit `*` passt auf alles und hat damit Vorrang vor dieser automatischen Durchwahl. Willst du bei einem Anlagenanschluss beides, lege für die Zentrale statt `*` eine Route mit der vollen Stammnummer (zum Beispiel `+49 30 123456`) und bei Bedarf eine mit der Durchwahl `0` an.

### Wenn keine Route passt {#keine-route}

Passt keine Route und gibt es keine Durchwahl, lehnt die Anlage den Anruf ab. Der Anbieter spielt dem Anrufer dann meist eine Ansage wie „Kein Anschluss unter dieser Nummer“. Lege deshalb immer eine Route `*` oder eine für die Hauptnummer an.

## Beispiele {#beispiele}

**Einzelanschluss mit mehreren Rufnummern (Mehrgeräteanschluss):**

| Rufnummer | Ziel |
|---|---|
| `030 1234567` | Sprachmenü „Hauptmenü“ |
| `030 1234568` | Gruppe „Buchhaltung“ |
| `*` | Gruppe „Empfang“ |

**Anlagenanschluss `+49 30 123456`:**

| Rufnummer | Ziel |
|---|---|
| `+49 30 123456` | Anrufkette „Zentrale“ (Anruf auf die Stammnummer ohne Durchwahl) |
| `0` | Anrufkette „Zentrale“ (Durchwahl -0) |
| `50` | Warteschlange „Support“ |
| (keine Route) | `-101`, `-102` … klingeln automatisch bei den Nebenstellen |
