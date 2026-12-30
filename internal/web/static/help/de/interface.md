# Bedienung der Oberfläche

Die Oberfläche ist für alle Seiten gleich aufgebaut. Wenn du dieses Kapitel kennst, findest du dich überall zurecht.

## Anmelden und abmelden {#anmelden}
<!-- keywords: Login, Logout, Passwort vergessen, Sitzung, gesperrt -->

![Die Anmeldeseite](img/de-login.webp "Anmeldung mit Benutzer und Passwort. Unten lässt sich die Sprache wählen.")

- Melde dich mit Benutzername und Passwort an. Die Benutzer verwaltet ein Administrator unter [Einstellungen → Benutzer](users).
- **Abmelden** steht unten in der Seitenleiste.
- Die Anmeldung bleibt im Browser erhalten, bis du dich abmeldest oder die Sitzung nach 12 Stunden abläuft. Danach zeigt die Anlage wieder die Anmeldeseite.
- Nach zu vielen falschen Passwörtern sperrt die Anlage die IP-Adresse für eine Weile. Siehe [Sicherheit](security). Am PC der Anlage selbst (127.0.0.1) wirst du nie gesperrt.

> [!TIP]
> Passwort vergessen? Ein anderer Administrator kann es unter Einstellungen → Benutzer neu setzen. Gibt es keinen, lässt sich das Passwort nicht zurückholen. Lege deshalb am besten gleich einen zweiten Administrator an und bewahre die Passwörter sicher auf.

## Die Seitenleiste {#seitenleiste}
<!-- keywords: Menü, Navigation, Sidebar, einklappen, ausklappen, Leiste -->

Links steht die Seitenleiste mit allen Seiten, aufgeteilt in **Übersicht**, **Telefonie** und **System**. Die aktive Seite ist blau hinterlegt.

![Die Übersicht mit Seitenleiste](img/de-dashboard.webp "Seitenleiste links, Inhalt rechts. Unten stehen Sprache, Live-Anzeige, Einklappen und Abmelden.")

Unten in der Leiste findest du:

- **Sprache:** Die Oberfläche gibt es in zehn Sprachen. Die Wahl wird für deinen Benutzer gespeichert.
- **Live-Anzeige:** „Live“ (grün) heißt, die Seite bekommt Änderungen sofort, etwa wenn ein Telefon klingelt. „Getrennt“ (grau) heißt, die Verbindung ist unterbrochen. Die Seite verbindet sich von selbst neu.
- **Menü einklappen:** Macht die Leiste schmal, nur noch mit Symbolen. Fährst du mit der Maus über ein Symbol, erscheint der Name. Der Browser merkt sich die Einstellung.
- **Abmelden.**

![Eingeklappte Seitenleiste](img/de-sidebar-collapsed.webp "Eingeklappt bleibt mehr Platz für Tabellen.")

## Auf dem Handy und in schmalen Fenstern {#handy}
<!-- keywords: Smartphone, Tablet, mobil, Hamburger -->

Ist das Fenster schmaler als 900 Pixel, verschwindet die Leiste. Oben links öffnet der Knopf ☰ sie als ausklappbares Menü. Ein Tipp auf eine Seite, auf den dunklen Hintergrund oder die Taste [[Esc]] schließt es wieder.

![Menü auf dem Handy](img/de-sidebar-phone.webp "Auf dem Handy klappt das Menü über den Inhalt.")

## Seiten, Listen und Dialoge {#seiten}
<!-- keywords: Dialog, Bearbeiten, Speichern, Löschen, Abbrechen, Tabelle -->

- Jede Seite beginnt mit einem **Titel**, einer kurzen Erklärung und rechts den wichtigsten Knöpfen, etwa **Neue Nebenstelle**. Daneben steht der Knopf **Hilfe**, der zum passenden Kapitel führt.
- **Listen** zeigen die Einträge. **Bearbeiten** öffnet einen Dialog.
- In **Dialogen** speicherst du mit **Speichern**. **Abbrechen** oder [[Esc]] schließt ohne Änderung. **Löschen** steht links unten und fragt vorher nach.
- Ist eine Eingabe falsch, erscheint die Fehlermeldung rot im Dialog, zum Beispiel „Diese Nummer ist schon vergeben“.
- Kurze Bestätigungen wie „Gespeichert“ erscheinen unten für ein paar Sekunden.
- Leere Listen zeigen Rufus mit einem Hinweis, was du dort anlegen kannst.

## Live-Aktualisierung {#live}
<!-- keywords: Echtzeit, aktualisieren, neu laden, WebSocket -->

Du musst nichts neu laden. Status der Telefone, laufende Gespräche, Warteschlangen, neue Nachrichten, Trunk-Status, Sperren und Sicherungen aktualisieren sich von selbst. Grundlage ist eine dauerhafte Verbindung zur Anlage (WebSocket). Zeigt die Leiste „Getrennt“, ist die Anlage nicht erreichbar oder wird gerade neu gestartet.

## Tastatur und Barrierefreiheit {#tastatur}
<!-- keywords: Tastatur, Screenreader, barrierefrei, Accessibility, Tab -->

- Alle Funktionen sind per Tastatur erreichbar ([[Tab]], [[Enter]], [[Esc]]).
- Der erste [[Tab]] auf einer Seite zeigt den Link „Zum Inhalt springen“.
- [[?]] öffnet die Hilfe zur aktuellen Seite.
- Die Oberfläche ist auf Kontraste, Beschriftungen und Screenreader geprüft (WCAG 2 AA).

## „Seite nicht gefunden“ {#nicht-gefunden}

Rufus sucht vergeblich, wenn die Adresse nicht existiert oder deine Rolle die Seite nicht sehen darf (zum Beispiel die Einstellungen mit der Rolle „Nur ansehen“). Der Knopf führt zurück zur Übersicht.
