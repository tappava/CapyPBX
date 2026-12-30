# Installation & Betrieb

Die Anlage ist ein einziges Programm, `capypbx.exe`. Es braucht keine Installation und keine weitere Software. Ein kleiner PC oder eine virtuelle Maschine reicht für ein Büro.

<!-- keywords: installieren, Installation, Windows, Server, Systemvoraussetzungen, Hardware, exe, starten, beenden, Betrieb, Datenordner -->

## Voraussetzungen {#voraussetzungen}

- Windows 10 oder 11, oder Windows Server 2016 und neuer, 64 Bit.
- Ein Rechner, der durchläuft. Rechenleistung braucht die Anlage kaum, ein einfacher Mini-PC genügt.
- Eine **feste IP-Adresse** im Netz (im Router als DHCP-Reservierung einstellen). Sonst finden die Telefone die Anlage nach einem Neustart des Routers vielleicht nicht mehr.
- Für Telefonie nach draußen: ein SIP-Anschluss bei einem Telefonanbieter, siehe [Trunks](trunks).

## Starten und beenden {#starten}
<!-- keywords: Doppelklick, Konsole, Fenster, Strg+C, Datenordner, -data -->

1. Entpacke die Anlage in einen Ordner, zum Beispiel `D:\CapyPBX`.
2. Doppelklick auf `capypbx.exe`. Ein Konsolenfenster zeigt die Adresse, und der Browser öffnet `http://localhost:8080`.
3. Beim ersten Start steht das Passwort für `admin` im Fenster und in `data\ADMIN-PASSWORD.txt`. Weiter geht es unter [Erste Schritte](firststeps).

Die Anlage läuft, solange das Fenster offen ist. Beenden mit [[Strg]]+[[C]] im Fenster oder durch Schließen des Fensters. Laufende Gespräche werden dabei getrennt.

Alle Daten liegen im Ordner `data` neben der `.exe`:

| Was | Wo |
|---|---|
| Datenbank (alle Einstellungen, Ansagen, Nachrichten) | `data\capypbx.db` |
| Grundeinstellungen (Ports usw.) | `data\capypbx.json` |
| Hauptschlüssel für gespeicherte Passwörter | `data\master.key` |
| Protokolldateien | `data\logs` |
| Sicherungen (eingebauter Ordner) | `data\backups` |
| Firmware für Telefone | `data\firmware` |

Einen anderen Datenordner wählst du beim Start: `capypbx.exe -data E:\pbx-daten`.

> [!WARNING]
> Ohne `master.key` lassen sich die gespeicherten Passwörter (SIP, Trunks, Sicherungsziele) nicht mehr lesen. Lösche die Datei nie und kopiere den Datenordner nur komplett. Am einfachsten sicherst du alles mit der eingebauten [Datensicherung](backups).

## Automatisch mit Windows starten {#autostart}
<!-- keywords: Autostart, Dienst, Service, Aufgabenplanung, Task Scheduler, beim Hochfahren, shell:startup -->

Zwei Wege:

- **Einfach:** [[Win]]+[[R]], `shell:startup` eingeben, und in den Ordner, der sich öffnet, eine Verknüpfung zu `capypbx.exe` legen. Die Anlage startet, wenn sich ein Benutzer anmeldet.
- **Ohne Anmeldung (empfohlen für Server):** In der **Aufgabenplanung** eine Aufgabe anlegen: Trigger „Beim Start“, Aktion „Programm starten“ mit `capypbx.exe`, „Starten in“ auf den Ordner der Anlage setzen, und „Unabhängig von der Benutzeranmeldung ausführen“ wählen. Unter Einstellungen „Aufgabe beenden, falls sie länger läuft als“ abschalten.

## Firewall und Router {#firewall}
<!-- keywords: Firewall, Windows-Firewall, Ports, Portfreigabe, Portweiterleitung, Router, Fritzbox, SIP ALG, NAT, freigeben -->

Die Anlage verändert die Windows-Firewall nicht. Fragt Windows beim ersten Start nach, erlaube den Zugriff für **private Netzwerke**. Oder lege die Regel selbst an (PowerShell als Administrator):

```
$exe = "D:\CapyPBX\capypbx.exe"
New-NetFirewallRule -DisplayName "CapyPBX" -Direction Inbound -Program $exe -Action Allow -Profile Private,Domain
```

Diese Ports benutzt die Anlage (änderbar unter [Einstellungen](settings#netzwerk)):

| Was | Port | Gebraucht für |
|---|---|---|
| Weboberfläche und API | TCP 8080 | Browser, Telefone holen ihre Konfiguration |
| SIP | UDP und TCP 5060 | Telefone, Telefonanbieter |
| SIP über TLS | TCP 5061 | Telefone mit Verschlüsselung (optional) |
| Sprache (RTP) | UDP 10000–10999 | jedes Gespräch |
| Plug and Play | UDP 5060, Multicast 224.0.1.75 | Telefone finden die Anlage selbst |

Für Telefone im eigenen Netz und einen Telefonanbieter, bei dem sich die Anlage anmeldet, musst du im Router **nichts** weiterleiten. Weiterleitungen braucht es nur für Telefone außerhalb des Büros (Homeoffice). Dann zusätzlich die **Öffentliche IP-Adresse** in den [Einstellungen](settings#netzwerk) eintragen.

> [!TIP]
> Schalte im Router „SIP ALG“ (bei manchen Routern „SIP-Helper“) aus. Diese Funktion verändert SIP-Nachrichten und ist eine häufige Ursache für einseitige Sprache und abbrechende Gespräche.

## Auf eine neue Version aktualisieren {#update}
<!-- keywords: Update, aktualisieren, neue Version, upgrade -->

1. Unter [Einstellungen → Sicherungen](backups#jetzt) **Jetzt sichern**.
2. Die Anlage beenden.
3. `capypbx.exe` durch die neue Datei ersetzen. Der Ordner `data` bleibt, wie er ist.
4. Die Anlage wieder starten. Nötige Änderungen an der Datenbank macht sie beim Start selbst.

Ob es eine neue Version gibt, zeigt die [Übersicht](dashboard#update). Die Telefone bleiben während des Updates eingerichtet und melden sich nach dem Start von selbst wieder an.

## Auf einen anderen PC umziehen {#umzug}
<!-- keywords: Umzug, neuer Server, migrieren, Hardware tauschen -->

Am einfachsten über eine Sicherung: alte Anlage sichern, auf dem neuen PC die Anlage starten und die Sicherung einspielen. Siehe [Wiederherstellen](backups#wiederherstellen). Alternativ die alte Anlage beenden und den ganzen Ordner mit `data` kopieren.

Bekommt der neue PC die IP-Adresse des alten, finden Telefone und Anbieter ihn ohne weitere Änderung.
