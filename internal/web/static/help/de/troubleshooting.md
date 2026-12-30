# Probleme lösen

Hier stehen die häufigsten Probleme mit ihren Ursachen, vom wahrscheinlichsten zum seltensten. Fast immer hilft ein Blick ins [Protokoll](logs): Stelle bei Telefon- oder Anbieterproblemen den Bereich `sip` auf **Debug** und versuche es noch einmal.

<!-- keywords: Problem, Fehler, geht nicht, funktioniert nicht, FAQ, Hilfe, Störung, kaputt, Support -->

## Die Weboberfläche lässt sich nicht öffnen {#weboberflaeche}
<!-- keywords: Seite lädt nicht, nicht erreichbar, localhost, Browser, 8080 -->

- Läuft die Anlage? Das Konsolenfenster muss offen sein. Steht dort ein Fehler wie „address already in use“, benutzt ein anderes Programm den Port 8080. Beende es oder ändere den Port in `data\capypbx.json` (`"http": {"listen": ":8081"}`).
- Am PC der Anlage selbst `http://localhost:8080` probieren. Klappt das, aber nicht von einem anderen PC aus, blockiert die Windows-Firewall. Siehe [Firewall](installation#firewall).
- Wurde der Port in den [Einstellungen](settings#netzwerk) geändert, gilt nach dem Neustart der neue.
- Nach mehreren falschen Passwörtern ist deine IP-Adresse gesperrt, die Seite antwortet dann gar nicht. Warte die Sperre ab oder hebe sie am PC der Anlage unter [Sicherheit](security#sperren) auf.

## Anmeldung klappt nicht / Passwort vergessen {#anmeldung}
<!-- keywords: Passwort falsch, Login geht nicht, admin Passwort, ausgesperrt -->

- Groß- und Kleinschreibung beachten. Benutzername und Passwort unterscheiden sie.
- Beim ersten Start steht das Passwort für `admin` in `data\ADMIN-PASSWORD.txt`.
- Ein anderer Administrator kann dein Passwort unter [Benutzer](users#bearbeiten) neu setzen.
- Nach 5 Fehlversuchen in 10 Minuten bist du für 15 Minuten gesperrt. Am PC der Anlage (`localhost`) wirst du nie gesperrt.

## Ein Telefon meldet sich nicht an {#telefon-offline}
<!-- keywords: Telefon offline, grau, Registrierung, Anmeldung fehlgeschlagen, 401, 403, nicht registriert -->

Die Nebenstelle steht auf **Offline** (grau). Prüfe der Reihe nach:

1. **Gesperrt?** Steht die IP-Adresse des Telefons unter [Sicherheit](security#sperren)? Dann war das Passwort falsch. Erst das Passwort korrigieren, dann entsperren.
2. **Passwort und Benutzer:** Benutzername ist die Nummer der Nebenstelle, das Passwort steht unter [SIP-Zugangsdaten](extensions#passwort). Telefone, die die Anlage selbst einrichtet, bekommen beides automatisch.
3. **Nebenstelle aktiv?** Eine deaktivierte Nebenstelle nimmt keine Anmeldung an.
4. **Netzwerk:** Erreicht das Telefon die Anlage? Die Adresse der Anlage muss stimmen, und die Firewall muss UDP 5060 durchlassen.
5. **Protokoll:** Bereich `sip`, nach der Nummer suchen. Kommt gar nichts an, liegt es am Netzwerk. Steht dort „wrong password“, am Passwort.

## Ein Yealink-Telefon richtet sich nicht automatisch ein {#provisionierung}
<!-- keywords: Provisionierung klappt nicht, Auto Provision, Telefon erscheint nicht, nicht zugewiesen, Plug and Play -->

- Erscheint das Telefon auf der Seite [Telefone](phones#liste)? Wenn nicht, hat es die Anlage nicht gefunden. Plug and Play klappt nur im selben Netzsegment und mit Werkseinstellungen. Sonst die Provisionierungs-Adresse per DHCP-Option 66 oder von Hand eintragen (siehe [Wie ein Telefon die Anlage findet](phones#finden)).
- Steht es dort als **Nicht zugewiesen**, fehlt nur noch die Nebenstelle. [Zuweisen](phones#zuweisen).
- Wurde die Provisionierungs-Adresse neu erzeugt, müssen alle Telefone die neue bekommen.
- Im [Protokoll](logs) zeigt der Bereich `provisioning`, ob und wann das Telefon seine Datei abgeholt hat.

## Ich höre nichts, oder nur einer hört den anderen {#kein-ton}
<!-- keywords: einseitig, kein Ton, keine Sprache, Stille, one way audio, RTP, NAT -->

Das ist fast immer ein Netzwerkproblem (NAT/Firewall) mit den Sprachpaketen (RTP):

- Die Windows-Firewall muss UDP 10000–10999 durchlassen. Mit der Programm-Regel aus der [Installation](installation#firewall) ist das erledigt.
- **SIP ALG** im Router ausschalten.
- Bei externen Gesprächen über den Anbieter oder bei Telefonen im Homeoffice: Die **Öffentliche IP-Adresse** in den [Einstellungen](settings#netzwerk) eintragen.
- Passen die Codecs? Telefon und Anlage brauchen mindestens einen gemeinsamen, siehe [Codecs](extensions#codecs).

## Gespräche brechen nach etwa 30 Sekunden ab {#abbruch}
<!-- keywords: Abbruch nach 30 Sekunden, Gespräch getrennt, ACK -->

Typisches Zeichen für SIP ALG im Router oder eine Firewall, die SIP-Antworten nicht durchlässt. SIP ALG ausschalten und die Firewall-Regel prüfen. Auch eine falsche **Öffentliche IP-Adresse** kann die Ursache sein.

## Der Trunk ist rot (Fehler) {#trunk-fehler}
<!-- keywords: Trunk Fehler, Provider, Anbieter, 401 Unauthorized, 403 Forbidden, Timeout, Registrierung Provider -->

- **401 Unauthorized** oder **403 Forbidden:** Benutzername, Passwort oder Registrar stimmen nicht. Die Daten genau so übernehmen, wie der Anbieter sie angibt. Siehe [Trunks](trunks#felder) und die [Anbieter-Beispiele](trunks#anbieter).
- **Timeout / keine Antwort:** Erreicht die Anlage das Internet? Stimmt der Servername? Manche Anbieter erlauben nur Anmeldungen aus ihrem eigenen Netz (zum Beispiel nur über ihren DSL-Anschluss).
- **Testen** auf der Seite Trunks meldet sich sofort neu an und zeigt die Antwort.

## Anrufe von außen kommen nicht an {#eingehend}
<!-- keywords: eingehend, niemand klingelt, Anruf kommt nicht an, besetzt von außen, 404 -->

- Ist der Trunk **Registriert**? Ohne Registrierung schickt der Anbieter keine Anrufe.
- Gibt es eine passende [eingehende Route](routing#eingehend)? Ohne eine passende Route lehnt die Anlage den Anruf ab. Eine Route mit der Nummer `*` fängt alles auf.
- Greift gerade eine [Zeitregel](timectl#regeln) und leitet den Anruf woandershin, zum Beispiel auf den Anrufbeantworter?
- Im Protokoll (Bereich `sip`) siehst du, welche Nummer der Anbieter schickt. Sie muss zur Route passen.

## Nach draußen telefonieren geht nicht {#ausgehend}
<!-- keywords: rauswählen, Amt, ausgehend, keine Verbindung, Anruf nach außen, nicht erlaubt, 403 -->

- Gibt es eine [ausgehende Route](routing#ausgehend), deren Präfix zur gewählten Nummer passt (zum Beispiel `0`)?
- Darf die Nebenstelle das Ziel anrufen? Siehe [Darf anrufen](extensions#berechtigungen). Ausland, Mobilfunk und Sondernummern sind getrennt freizugeben.
- Ist der Trunk registriert und hat freie Gespräche?
- Lehnt der Anbieter die Absendernummer ab, prüfe die [Rufnummer nach außen](extensions#rufnummer).

## Beim Anrufer erscheint die falsche Nummer {#rufnummer}
<!-- keywords: Rufnummer falsch, CLIP, Absendernummer, unterdrückt, Caller ID -->

Die Nummer, die der Angerufene sieht, bestimmt die [Rufnummer nach außen](extensions#rufnummer) der Nebenstelle oder die Hauptnummer des Trunks. Der Anbieter muss die Nummer zulassen. Viele Anbieter ersetzen unbekannte Nummern durch die Hauptnummer.

## Ein Anruf klingelt nicht bei allen in der Gruppe {#gruppe}
<!-- keywords: Gruppe klingelt nicht, Mitglied, nicht stören -->

- Nebenstellen mit **Nicht stören** oder ohne angemeldetes Telefon werden übersprungen.
- Bei den Strategien „der Reihe nach“ und „reihum“ klingelt immer nur ein Telefon. Siehe [Gruppen](groups).
- Ist das Mitglied gerade im Gespräch, klingelt es dort nicht.

## Die Nachrichtenlampe leuchtet nicht / leuchtet weiter {#lampe}
<!-- keywords: MWI, Lampe, Nachricht, blinkt -->

Siehe [Nachrichtenlampe](voicemail#lampe). Die Lampe zeigt ungehörte Nachrichten der Mailbox, die zur Nebenstelle gehört. Sobald alle als gehört markiert sind, geht sie aus.

## E-Mails vom Anrufbeantworter kommen nicht an {#email}
<!-- keywords: E-Mail kommt nicht, SMTP, Mail, Spam -->

- Ist der [Mailserver](voicemail#mailserver) eingetragen? **Test-E-Mail** zeigt sofort, ob es klappt.
- Hat die Mailbox eine E-Mail-Adresse?
- Im Spam-Ordner nachsehen. Der Absender sollte eine Adresse sein, die der Mailserver verschicken darf.

## Ansagen klingen schlecht oder werden nicht abgespielt {#ansage}
<!-- keywords: Ansage leise, verzerrt, MP3, WAV, Ansage fehlt -->

Die Anlage wandelt hochgeladene WAV- und MP3-Dateien selbst ins Telefonformat um. Sehr leise oder übersteuerte Aufnahmen bleiben das auch am Telefon. Fehlt eine Ansage in der Sprache des Anrufers, wird eine andere Sprache genommen. Siehe [Ansagen & Musik](audio).

## Ich habe mich selbst gesperrt {#gesperrt}
<!-- keywords: ausgesperrt, IP gesperrt, Bann aufheben -->

Am PC der Anlage selbst wirst du nie gesperrt: Dort `http://localhost:8080` öffnen und unter [Sicherheit](security#sperren) **Entsperren**. Trage dein Büronetz in die [Ausnahmeliste](security#ausnahmen) ein, damit es nicht wieder passiert.

## Die Anlage startet nicht {#start}
<!-- keywords: startet nicht, Fenster schließt sich, Absturz, Fehler beim Start -->

Starte `capypbx.exe` aus einer Eingabeaufforderung (`cmd`), dann bleibt die Fehlermeldung sichtbar. Häufige Ursachen:

- Ein Port ist belegt (`address already in use`): Ein anderes Programm, oft ein zweiter Start der Anlage oder eine andere Telefonsoftware, benutzt ihn.
- Der Datenordner ist schreibgeschützt: Die Anlage braucht Schreibrechte in `data`.
- `capypbx.json` enthält einen Tippfehler: Datei umbenennen, die Anlage legt beim Start eine neue mit Vorgaben an.

## Ich komme nicht weiter {#support}

Exportiere das Protokoll (mit `sip` auf Debug) unter [Protokoll → Exportieren](logs#export) und schicke es zusammen mit einer kurzen Beschreibung an deinen Ansprechpartner. Die Versionsnummer steht auf der [Übersicht](dashboard) unter dem Titel.
