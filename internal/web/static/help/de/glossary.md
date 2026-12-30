# Begriffe

Kurze Erklärungen der Fachbegriffe, die in der Anlage und in dieser Hilfe vorkommen.

<!-- keywords: Glossar, Lexikon, Begriff, Erklärung, Abkürzung, was ist, was bedeutet -->

| Begriff | Erklärung |
|---|---|
| **Agent** | Ein Mitarbeiter, der Anrufe aus einer [Warteschlange](queues) annimmt. Er kann sich an- und abmelden und Pause machen. |
| **Amtsholung** | Die Ziffer, die man vor eine externe Nummer wählt, meist `0`. Wird in den [ausgehenden Routen](routing#ausgehend) festgelegt. |
| **Anrufkette** | Mehrere Stufen nacheinander: erst klingelt A, dann B, dann der Anrufbeantworter. Siehe [Anrufketten](chains). |
| **API** | Programmierschnittstelle, über die andere Programme die Anlage steuern. Siehe [API](api). |
| **BLF** | Busy Lamp Field: Tasten am Telefon, deren Lampe zeigt, ob ein Kollege telefoniert. Siehe [Leitungstasten](linekeys). |
| **CIDR** | Schreibweise für ein Netz, zum Beispiel `192.168.1.0/24` für alle Adressen von 192.168.1.0 bis 192.168.1.255. |
| **CLIP / Rufnummer** | Die Nummer, die beim Angerufenen angezeigt wird. Siehe [Rufnummer nach außen](extensions#rufnummer). |
| **CLIR** | Rufnummer unterdrücken: Der Angerufene sieht „anonym“. Siehe [Rufnummer unterdrücken](phone-usage#unterdruecken). |
| **Codec** | Verfahren, mit dem Sprache digital übertragen wird. G.722 klingt besser (HD), G.711 (PCMA/PCMU) geht überall, Opus ist sparsam. Siehe [Codecs](extensions#codecs). |
| **DHCP-Option 66** | Eine Einstellung im Router, die neuen Telefonen sagt, wo sie ihre Konfiguration holen. Siehe [Telefone](phones#finden). |
| **DID / Durchwahl** | Eine eigene Rufnummer von außen für eine Nebenstelle, zum Beispiel 089 1234-101. Siehe [Durchwahlen](routing#durchwahl). |
| **DND** | Do Not Disturb, „Nicht stören“. Anrufe gelten als besetzt. |
| **Fail2ban** | Schutz, der IP-Adressen nach zu vielen Fehlversuchen sperrt. Siehe [Sicherheit](security). |
| **Firmware** | Die Software im Telefon selbst. Die Anlage kann sie verteilen, siehe [Modelle und Firmware](phones#firmware). |
| **Gruppe** | Mehrere Nebenstellen unter einer Nummer, zum Beispiel der Vertrieb. Siehe [Gruppen](groups). |
| **Heranholen (Pickup)** | Einen Anruf, der bei einem Kollegen klingelt, am eigenen Telefon annehmen. Siehe [Heranholen](phone-usage#heranholen). |
| **IVR / Sprachmenü** | „Für den Vertrieb drücken Sie die 1 …“. Siehe [Sprachmenüs](ivr). |
| **Kennziffer / Code** | Eine Tastenfolge mit `*` oder `#`, die eine Funktion der Anlage auslöst, zum Beispiel `*76` für Nicht stören. Einstellbar unter [Codes](settings#codes). |
| **Konferenzraum** | Eine Nummer, unter der mehrere Anrufer miteinander sprechen. Siehe [Konferenzräume](conferences). |
| **MAC-Adresse** | Die feste Hardware-Adresse eines Telefons, steht auf dem Aufkleber unten. Daran erkennt die Anlage das Gerät. |
| **Mailbox** | Ein Anrufbeantworter in der Anlage. Siehe [Anrufbeantworter](voicemail). |
| **Makeln** | Zwischen zwei Gesprächen hin- und herschalten. |
| **MWI** | Message Waiting Indicator, die Nachrichtenlampe am Telefon. |
| **NAT** | Ein Router, der mehrere Geräte hinter einer öffentlichen IP-Adresse versteckt. Ursache vieler Tonprobleme, siehe [Probleme lösen](troubleshooting#kein-ton). |
| **Nebenstelle** | Eine interne Rufnummer mit Telefon, zum Beispiel 101. Siehe [Nebenstellen](extensions). |
| **Parken** | Ein Gespräch auf einem Parkplatz (zum Beispiel `71`) ablegen, damit es an jedem Telefon übernommen werden kann. Siehe [Gespräche parken](phone-usage#parken). |
| **Provisionierung** | Die automatische Einrichtung der Telefone durch die Anlage. Siehe [Telefone](phones). |
| **Registrieren** | Ein Telefon oder die Anlage meldet sich mit Benutzer und Passwort an, damit es Anrufe bekommt. |
| **Route** | Eine Regel, wohin Anrufe gehen: [ausgehend](routing#ausgehend) zu welchem Trunk, [eingehend](routing#eingehend) zu welchem Ziel. |
| **RTP** | Das Verfahren, mit dem die eigentliche Sprache übertragen wird, auf den RTP-Ports. |
| **Servicelevel** | Anteil der Anrufer in einer Warteschlange, die innerhalb einer Zielzeit angenommen wurden. |
| **SIP** | Session Initiation Protocol, die Sprache, in der Telefone, Anlage und Anbieter miteinander reden. |
| **SIP ALG** | Router-Funktion, die SIP verändert und oft stört. Sollte aus sein. |
| **Sperrliste** | Rufnummern, deren Anrufe die Anlage abweist. Siehe [Sperrliste](security#sperrliste). |
| **TLS** | Verschlüsselung der SIP-Verbindung, siehe [Zertifikat](settings#certificate). |
| **Trunk** | Die Verbindung zu einem Telefonanbieter, über die Gespräche nach draußen gehen. Siehe [Trunks](trunks). |
| **TTS** | Text to Speech: aus geschriebenem Text eine Ansage erzeugen. Siehe [Ansagen & Musik](audio). |
| **Vermitteln** | Ein Gespräch an einen Kollegen weitergeben, mit oder ohne Rückfrage. Siehe [Vermitteln](phone-usage#vermitteln). |
| **Vorlage** | Gemeinsame Tasten und Zusatzeinstellungen für mehrere Nebenstellen und Telefone. Siehe [Vorlagen](phones#vorlagen). |
| **Wartemusik** | Musik, die ein Anrufer beim Halten oder Warten hört. |
| **Warteschlange** | Anrufer warten mit Musik, bis ein Agent frei ist. Siehe [Warteschlangen](queues). |
| **Zeitplan / Zeitregel** | Öffnungszeiten und Ausnahmen, nach denen Anrufe anders geleitet werden. Siehe [Zeitsteuerung](timectl). |
