# Willkommen bei CapyPBX

CapyPBX ist eine komplette Telefonanlage für Büro, Praxis oder Betrieb in einem einzigen Programm. Sie verbindet deine Tischtelefone (vor allem Yealink) untereinander, mit deinem Telefonanbieter und mit der Außenwelt. Eingerichtet und bedient wird alles hier im Browser.

Diese Hilfe erklärt jede Seite, jedes Feld und jede Funktion. Du kannst sie von vorne nach hinten lesen, gezielt [durchsuchen](#suche) oder über den Knopf **Hilfe** oben rechts auf jeder Seite direkt zum passenden Kapitel springen.

> [!RUFUS]
> Ich bin Rufus, das Capybara der Anlage. Wo ich auftauche, gibt es einen kleinen Tipp aus der Praxis.

## Was die Anlage kann {#funktionen}
<!-- keywords: Funktionsumfang, Überblick, Features, Leistungsmerkmale -->

| Bereich | Was du damit machst | Kapitel |
|---|---|---|
| Nebenstellen | Jede Person oder jedes Telefon bekommt eine interne Nummer, z. B. 101. Mit Weiterleitungen, Wahlberechtigungen, Codecs und Live-Status. | [Nebenstellen](extensions) |
| Gruppen | Mehrere Telefone klingeln gemeinsam oder nacheinander, z. B. „Vertrieb“. | [Gruppen](groups) |
| Anrufketten | Ein Anruf wandert Stufe für Stufe weiter, z. B. erst Empfang, dann Vertrieb, dann Anrufbeantworter. | [Anrufketten](chains) |
| Anrufe | Alle Anrufe der Anlage an einer Stelle, mit Filtern für verpasste, eingehende und ausgehende. | [Anrufe](calls) |
| Warteschlangen | Anrufer warten mit Musik und Positionsansage, bis ein Mitarbeiter frei ist. | [Warteschlangen](queues) |
| Konferenzräume | Mehrere Anrufer sprechen miteinander, mit PIN, Leitung und Stummschalten. | [Konferenzräume](conferences) |
| Gespräche parken | Ein Gespräch auf einem Parkplatz ablegen und an jedem Telefon übernehmen. | [Gespräche parken](groups#parken) |
| Sprachmenüs | „Für den Vertrieb drücken Sie die 1 …“ mit Untermenüs und Durchwahl. | [Sprachmenüs](ivr) |
| Anrufbeantworter | Mailboxen mit PIN, Abhören am Telefon und Versand per E-Mail. | [Anrufbeantworter](voicemail) |
| Gesprächsaufzeichnung | Automatisch oder auf Wunsch per `*1`, mit Ansage und automatischem Löschen. | [Gesprächsaufzeichnung](recording) |
| Ansagen & Musik | Eigene Ansagen hochladen, am Telefon aufnehmen oder aus Text erzeugen, dazu Wartemusik. | [Ansagen & Musik](audio) |
| Trunks & Routing | Verbindung zum Telefonanbieter, ausgehende und eingehende Regeln. | [Trunks](trunks), [Routing](routing) |
| Zeitsteuerung | Öffnungszeiten, Feiertage und Betriebsurlaub steuern, wohin Anrufe gehen. | [Zeitsteuerung](timectl) |
| Telefone | Yealink-Telefone richten sich selbst ein, mit Tasten, Vorlagen und Firmware. | [Telefone](phones) |
| Telefonbuch | Gemeinsames Telefonbuch mit Namensanzeige, Kurzwahl und VIP-Weiterleitung. | [Telefonbuch](phonebook) |
| Sicherheit | Eingebauter Schutz gegen Passwort-Raten (fail2ban), Sperrliste für lästige und anonyme Anrufer. | [Sicherheit](security) |
| Protokoll | Alles, was die Anlage tut, live und durchsuchbar. | [Protokoll](logs) |
| Am Telefon | Umleitung, Nicht stören, Rufnummer unterdrücken und mehr per Code, alle Codes einstellbar. | [Am Telefon](phone-usage) |
| Einstellungen | Netzwerk, Benutzer, API-Schlüssel, Codes, Aufzeichnung, Zertifikat und Datensicherung. | [Einstellungen](settings) |
| KI-Agenten | KI-Programme fragen die Anlage im lokalen Netzwerk ab und bedienen sie auf Wunsch (MCP). | [KI-Agenten](agents) |

## So ist die Anlage aufgebaut {#aufbau}
<!-- keywords: Architektur, Programm, exe, Datenbank, Browser -->

- **Ein Programm:** Die ganze Anlage ist eine einzige Datei (`capypbx.exe` unter Windows). Es gibt keinen Installer und keine Zusatzsoftware. Details stehen unter [Installation & Betrieb](installation).
- **Daten im Ordner `data`:** Datenbank, Aufnahmen, Protokolle, Schlüssel und Sicherungen liegen in einem Ordner neben dem Programm.
- **Bedienung im Browser:** Diese Oberfläche erreichst du unter `http://<Adresse-des-PCs>:8080`. Sie funktioniert am PC, Tablet und Handy.
- **Telefone sprechen SIP:** Die Telefone melden sich per SIP an der Anlage an. Gespräche laufen über die Anlage (RTP-Audio).
- **Alles ist auch per API erreichbar:** Andere Programme, zum Beispiel ein CRM, können die Anlage über dieselbe Schnittstelle steuern wie diese Oberfläche. Siehe [API & Schnittstellen](api). KI-Programme verbinden sich über den eingebauten MCP-Server, siehe [KI-Agenten](agents).

## Wer darf was? {#rollen}
<!-- keywords: Rollen, Rechte, Berechtigungen, Administrator, Bediener, Operator, Betrachter, nur ansehen -->

Jede Anmeldung an der Oberfläche hat eine Rolle:

| Rolle | Darf |
|---|---|
| **Administrator** | alles: einrichten, ändern, löschen, Einstellungen, Benutzer, Sicherungen |
| **Bediener** | alles sehen und Gespräche steuern (z. B. Gespräche beenden, Agenten an- und abmelden, Nachrichten anhören), aber nichts einrichten |
| **Nur ansehen** | nur lesen |

Die Seiten **Protokoll** und **Einstellungen** sehen nur Administratoren. Die Hilfe steht allen offen. Mehr dazu unter [Benutzer & Rollen](users).

## Die Hilfe benutzen {#suche}
<!-- keywords: Suche, suchen, finden, Hilfe benutzen, Tastenkürzel, Fragezeichen -->

- **Suche:** Tippe oben ins Suchfeld. Die Treffer erscheinen sofort, sortiert nach Relevanz, mit dem passenden Abschnitt und einer Vorschau. Du kannst nach Begriffen aus der Oberfläche suchen („Weiterleitung“, „Warteschlange“), nach Codes (`*97`) oder nach Problemen („kein Ton“). Umlaute kannst du auch als ae, oe und ue schreiben. Mit [[Enter]] öffnest du den ersten Treffer, mit [[Esc]] leerst du das Feld.
- **Hilfe zur aktuellen Seite:** Auf jeder Seite der Anlage steht oben rechts der Knopf **Hilfe**. Er öffnet das Kapitel genau zu dieser Seite. Außerhalb von Eingabefeldern geht das auch mit der Taste [[?]].
- **Inhaltsverzeichnis:** Links stehen alle Themen, gruppiert nach Bereichen. Längere Kapitel haben rechts oben einen Kasten „Auf dieser Seite“.
- **Bilder vergrößern:** Ein Klick auf einen Screenshot zeigt ihn groß.
- **Links teilen:** Jede Überschrift hat eine eigene Adresse. Fahre mit der Maus darüber und klicke auf das `#`, dann steht der Link in der Adresszeile.

> [!NOTE]
> Die Anleitung gibt es bisher auf Deutsch und Englisch. Ist die Oberfläche auf eine andere Sprache eingestellt, erscheint die Hilfe auf Englisch.

## Wo fange ich an? {#einstieg}

- Neu hier? Lies [Erste Schritte](firststeps). Dort geht es in zehn Schritten vom ersten Start bis zum ersten Gespräch nach draußen.
- Du willst wissen, wie die Oberfläche funktioniert? Siehe [Bedienung der Oberfläche](interface).
- Etwas klappt nicht? Schau in [Probleme lösen](troubleshooting).
- Ein Begriff ist unklar? Das [Glossar](glossary) erklärt SIP, Trunk, BLF und Co.
