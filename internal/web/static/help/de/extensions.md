# Nebenstellen

Eine Nebenstelle ist eine interne Rufnummer, zum Beispiel 101. Meist gehört sie zu einer Person oder einem Telefon. Auf der Seite **Nebenstellen** legst du sie an und siehst live, wer frei ist, wer telefoniert und wessen Telefon klingelt.

![Die Seite Nebenstellen](img/de-extensions.webp "Liste mit Live-Status, rechts die Details der ausgewählten Nebenstelle.")

<!-- keywords: Durchwahl, interne Nummer, Teilnehmer, Benutzer, Extension, Apparat -->

## Die Liste {#liste}

- **Statusfilter:** Die Knöpfe über der Liste filtern nach Status und zeigen, wie viele Nebenstellen gerade so sind: Alle, Frei, Im Gespräch, Klingelt, Nicht stören, Offline.
- **Suche:** Findet Nebenstellen nach Name oder Nummer.
- **Spalten:** Name und Nummer, Status, Aktivität (mit wem gerade gesprochen wird, mit Richtung → ausgehend, ← eingehend und laufender Dauer), Gerät (Modell und IP-Adresse des angemeldeten Telefons).
- Klingelt eine Nebenstelle, ist ihre Zeile hervorgehoben.
- Ein Klick auf eine Zeile zeigt rechts die **Details**. **Bearbeiten** öffnet den Dialog.

### Was die Status bedeuten {#status}
<!-- keywords: frei, besetzt, offline, klingelt, nicht stören, grün, rot, grau -->

| Status | Bedeutung |
|---|---|
| **Frei** (grün) | Ein Telefon ist angemeldet und nicht im Gespräch. |
| **Im Gespräch** (rot) | Die Nebenstelle telefoniert. |
| **Klingelt** (gelb) | Ein Anruf klingelt gerade an diesem Telefon. |
| **Nicht stören** (lila) | „Nicht stören“ ist an. Anrufe gelten als besetzt. |
| **Offline** (grau) | Kein Telefon ist angemeldet, oder die Nebenstelle ist deaktiviert. |

## Details und Aktionen {#details}
<!-- keywords: auflegen, Gespräch beenden, nicht stören, DND, letzte Anrufe, Anrufliste -->

Rechts neben der Liste siehst du zur ausgewählten Nebenstelle: Status, E-Mail, Codecs, Gerät mit Firmware, die Adresse, von der sich das Telefon angemeldet hat (mit Transport UDP/TCP/TLS und dem Hinweis **NAT**, wenn das Telefon hinter einem Router sitzt), wie lange die Anmeldung gilt, und die letzten fünf Anrufe mit Ergebnis. **Alle anzeigen** öffnet alle [Anrufe](calls) dieser Nummer.

Darunter stehen die Aktionen:

- **Nicht stören an/aus:** Schaltet „Nicht stören“ (DND) für diese Nebenstelle. Anrufe an sie gelten dann als besetzt. Es greift die Weiterleitung „Bei besetzt“ oder der Anrufbeantworter. Gruppen überspringen sie.
- **SIP-Zugangsdaten:** Zeigt Server, Benutzername, Passwort und Realm zum Einrichten eines Telefons von Hand, mit Knopf zum Kopieren.
- **Tasten:** Belegt die Funktionstasten des Telefons, siehe [Tasten & Besetztlampen](linekeys).
- **Auflegen:** Erscheint während eines Gesprächs und beendet es sofort.

![SIP-Zugangsdaten](img/de-ext-credentials.webp "Diese Daten trägst du im Telefon unter Konto/Account ein, wenn es sich nicht selbst einrichtet.")

## Nebenstelle anlegen und bearbeiten {#dialog}

**Neue Nebenstelle** oder **Bearbeiten** öffnet diesen Dialog:

![Der Dialog einer Nebenstelle](img/de-ext-dialog.webp "Alle Einstellungen einer Nebenstelle in einem Dialog.")

### Nummer und Name {#nummer}

- **Nummer:** 2 bis 6 Ziffern, nicht mit 0 beginnend (die 0 ist für die Amtsleitung reserviert). Jede Nummer darf es nur einmal geben, auch nicht gleichzeitig als Gruppe, Kette, Warteschlange, Sprachmenü oder Mailbox.
- **Name:** Wird im Display der Angerufenen und in allen Listen angezeigt.
- **E-Mail:** Für den Versand von Anrufbeantworter-Nachrichten, siehe [Anrufbeantworter](voicemail).
- **Sprache:** Sprache der Ansagen für diese Nebenstelle (zum Beispiel beim Abhören der Mailbox) und des Telefonmenüs, wenn das Telefon über die Anlage eingerichtet wird.

### Codecs {#codecs}
<!-- keywords: Codec, G.722, HD, G.711, Opus, a-law, Sprachqualität, Audio -->

Codecs bestimmen, wie die Sprache übertragen wird. Ein Haken schaltet einen Codec ein, die Pfeile ändern die Reihenfolge (Reihenfolge = Bevorzugung, oben steht der bevorzugte).

| Codec | Eigenschaft |
|---|---|
| **G.722 (HD)** | Breitband, klingt deutlich klarer. Standard bei Yealink. Empfohlen für interne Gespräche. |
| **G.711 a-law** | Klassische Telefonqualität. Standard in Europa bei Telefonanbietern. |
| **G.711 µ-law** | Wie a-law, aber in Nordamerika und Japan üblich. |
| **Opus** | Moderner, sehr effizienter Codec, gut bei schlechten Verbindungen. |

Mindestens ein Codec muss aktiv sein. Die Anlage handelt mit beiden Seiten den besten gemeinsamen Codec aus.

### Rufnummer nach außen {#rufnummer}
<!-- keywords: Absenderkennung, CLIP, Caller ID, angezeigte Nummer, Rufnummernanzeige -->

Die Nummer, die Angerufene draußen sehen. Leer bedeutet: die Nummer des Trunks. Bei einem Anlagenanschluss mit Durchwahlen trägst du die komplette Nummer ein, zum Beispiel `030 123456-25`. Ob der Anbieter eine Nummer akzeptiert, entscheidet er selbst.

### Rufnummer unterdrücken {#unterdruecken}
<!-- keywords: CLIR, anonym, Nummer unterdrücken, verbergen -->

**Rufnummer bei externen Anrufen unterdrücken** schickt Anrufe dieser Nebenstelle ohne Rufnummer nach draußen. Am Telefon schaltet `*32` das selbst um, `*31` vor einer Nummer gilt nur für diesen Anruf (siehe [Am Telefon](phone-usage#unterdruecken)).

### Gesprächsaufzeichnung {#aufzeichnung}

**Wie in den Einstellungen**, **Immer aufzeichnen** oder **Nie aufzeichnen**. Mehr unter [Gesprächsaufzeichnung](recording#nebenstelle).

### Weiterleiten {#weiterleiten}
<!-- keywords: Rufumleitung, Umleitung, Weiterleitung, Anrufweiterschaltung, Handy, bei besetzt, nach Zeit, keine Antwort -->

Vier Arten der Weiterleitung, jede unabhängig von den anderen. Eingetragen wird die Nummer so, wie man sie am Telefon wählen würde: intern (zum Beispiel `102` oder die Nummer einer Gruppe, Kette oder Mailbox) oder extern mit Amtsholung (zum Beispiel `00171 2345678`). Leer bedeutet aus.

| Feld | Wann |
|---|---|
| **Immer** | Jeder Anruf geht sofort weiter, das Telefon klingelt nicht. |
| **Bei besetzt** | Die Nebenstelle telefoniert schon, hat „Nicht stören“ an oder lehnt ab. |
| **Keine Antwort nach** | Nach der eingestellten Zeit (5 bis 300 Sekunden, Standard 20) ohne Annahme. |
| **Wenn offline** | Kein Telefon ist angemeldet, zum Beispiel weil es ausgeschaltet ist. |

> [!NOTE]
> Weiterleitungen gelten für Anrufe direkt an die Nebenstelle. Klingelt sie als Mitglied einer Gruppe, Kette oder Warteschlange, entscheidet die Gruppe, wie es weitergeht. Eine Weiterleitung auf die eigene Nummer ist nicht erlaubt, und Schleifen bricht die Anlage nach fünf Sprüngen ab.

### Anrufbeantworter der Nebenstelle {#mailbox}

Hat die Nebenstelle eine eigene Mailbox (anzulegen unter [Anrufbeantworter](voicemail)), nimmt diese ab, wenn keine Weiterleitung greift: nach der Zeit bei „Keine Antwort nach“, sofort bei besetzt oder offline.

### Darf anrufen {#berechtigungen}
<!-- keywords: Wahlberechtigung, Sperre, Auslandsgespräche, Sonderrufnummern, 0900, Handy sperren, Amtsberechtigung -->

Bestimmt, wohin die Nebenstelle nach draußen telefonieren darf:

| Berechtigung | Beispiele |
|---|---|
| **Intern** | andere Nebenstellen, Gruppen, Mailboxen |
| **Festnetz** | Ortsgespräche und Ferngespräche im Inland |
| **Mobilfunk** | Handynummern (015x, 016x, 017x) |
| **Ausland** | alles mit 00 bzw. + und anderer Landesvorwahl |
| **Sondernummern** | 0900, 0137, 0138, 0180, 0190, 012 und Auskunft 118xx, oft teuer |

Neue Nebenstellen dürfen Intern, Festnetz und Mobilfunk. Die Notrufe **110 und 112 sind immer erlaubt**, auch ohne Berechtigung und ohne Amtsholung.

### Aktiv {#aktiv}

Ist **Aktiv (Telefon darf sich anmelden)** aus, kann sich kein Telefon mit dieser Nebenstelle anmelden, und Anrufe an sie gelten als offline. Praktisch für Urlaubsvertretungen oder ausgeschiedene Mitarbeiter, ohne alles zu löschen.

### SIP-Passwort {#passwort}
<!-- keywords: SIP Passwort, Kennwort Telefon, Passwort anzeigen, kopieren, neues Passwort -->

Beim Anlegen erzeugt die Anlage ein langes, zufälliges Passwort. Beim Bearbeiten kannst du es mit **Anzeigen** sichtbar machen und mit **Kopieren** in die Zwischenablage legen. **Neues SIP-Passwort erzeugen** vergibt beim Speichern ein neues. Telefone, die über die Anlage eingerichtet werden, holen es sich automatisch. Von Hand eingerichtete Telefone musst du anpassen.

> [!TIP]
> Wer das Passwort einer Nebenstelle kennt, kann mit ihr telefonieren, auch auf deine Kosten nach draußen. Gib es nur weiter, wenn nötig, und erzeuge ein neues, wenn ein Telefon verloren geht.

## Nebenstelle löschen {#loeschen}

**Löschen** im Dialog entfernt die Nebenstelle nach einer Rückfrage. Angemeldete Telefone verlieren die Verbindung. Wird die Nebenstelle noch irgendwo verwendet (zum Beispiel als Ziel einer eingehenden Route), meldet die Anlage, wo.

## Ein Telefon von Hand einrichten {#von-hand}
<!-- keywords: Softphone, manuell, Zoiper, MicroSIP, Linphone, anderes Telefon, Fritzbox -->

Telefone, die sich nicht selbst einrichten (andere Hersteller, Softphones am PC oder Handy), trägst du mit den **SIP-Zugangsdaten** ein:

- **Server / Registrar / Proxy:** die Adresse des PCs mit der Anlage, Port 5060
- **Benutzer, Registrierungsname, Auth-Name:** die Nummer der Nebenstelle
- **Passwort:** das SIP-Passwort
- **Transport:** UDP oder TCP (Port 5060), TLS (Port 5061)

Mehrere Telefone dürfen sich mit derselben Nebenstelle anmelden. Dann klingeln alle gleichzeitig, und wer zuerst abhebt, hat das Gespräch.
