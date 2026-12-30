# Datensicherung

Die Anlage sichert sich selbst, auf Wunsch jede Nacht, verschlüsselt und an mehrere Orte gleichzeitig. Eine Sicherung enthält alles, um die Anlage auf einem anderen PC genau so wieder aufzubauen. Du findest sie unter **Einstellungen → Sicherungen**.

![Einstellungen, Reiter Sicherungen](img/de-settings-backups.webp "Zeitplan und Verschlüsselung, Ziele und die letzten Sicherungen.")

<!-- keywords: Backup, Sicherung, Datensicherung, Wiederherstellen, Restore, NAS, Netzlaufwerk, SFTP, S3, MinIO, verschlüsseln, tfabak, umziehen, neuer PC -->

## Was gesichert wird {#inhalt}

- die komplette Datenbank: Nebenstellen, Gruppen, Ketten, Warteschlangen, Sprachmenüs, Trunks, Routing, Zeitsteuerung, Telefone, Telefonbuch, Benutzer, API-Schlüssel, alle Ansagen, Wartemusik und Nachrichten auf den Anrufbeantwortern,
- den Hauptschlüssel `master.key`, mit dem die Anlage Passwörter in der Datenbank verschlüsselt,
- die Einstellungsdatei `capypbx.json`,
- die TLS-Zertifikate,
- auf Wunsch die Firmware-Dateien der Telefone (**Firmware der Telefone mitsichern**, macht die Sicherung deutlich größer).

Nicht gesichert werden die Protokolldateien.

Die Sicherung ist eine einzige Datei mit dem Namen `capypbx-JJJJ-MM-TT-HHMM.tfabak`. Sie wird im laufenden Betrieb erstellt, Gespräche werden nicht gestört.

## Zeitplan und Verschlüsselung {#zeitplan}
<!-- keywords: automatisch, täglich, Uhrzeit, Passwort, AES, aufbewahren, Generationen -->

**Zeitplan und Verschlüsselung** öffnet die Einstellungen:

| Feld | Bedeutung | Vorgabe |
|---|---|---|
| **Automatisch sichern** | Jeden Tag eine Sicherung. | an |
| **Uhrzeit** | Wann gesichert wird. | 03:00 |
| **Tägliche / Wöchentliche / Monatliche behalten** | Wie viele Sicherungen aufgehoben werden (siehe unten). | 7 / 4 / 12 |
| **Firmware der Telefone mitsichern** | Siehe oben. | aus |
| **Passwort für die Verschlüsselung** | Mit Passwort wird jede Sicherung mit AES-256 verschlüsselt. Leer = nicht verschlüsselt. | leer |

Beim Ändern lässt du das Passwort-Feld leer, um das bisherige Passwort zu behalten. **Verschlüsselung abschalten** entfernt es.

> [!WARNING]
> Ohne das Passwort lässt sich eine verschlüsselte Sicherung nicht wiederherstellen, auch nicht vom Hersteller. Schreib es auf und bewahre es getrennt von der Anlage auf.

> [!TIP]
> Verschlüssele immer, wenn die Sicherung den Rechner verlässt (Netzwerkfreigabe, SFTP, Cloud). Sie enthält Passwörter, Gesprächsdaten und Sprachnachrichten.

### Wie lange Sicherungen aufgehoben werden {#aufbewahren}
<!-- keywords: Retention, Großvater Vater Sohn, GFS, alte Sicherungen löschen -->

Nach jeder Sicherung räumt die Anlage an jedem Ziel auf (Großvater-Vater-Sohn-Prinzip). Mit den Vorgaben bleiben:

- für jeden der letzten **7 Tage** die neueste Sicherung des Tages,
- für jede der letzten **4 Wochen** die neueste der Woche,
- für jeden der letzten **12 Monate** die neueste des Monats.

So hast du mit etwa 20 Dateien ein ganzes Jahr abgedeckt. Die neueste Sicherung bleibt immer erhalten. Andere Dateien im Ordner rührt die Anlage nie an.

## Ziele {#ziele}
<!-- keywords: Ziel, Speicherort, Netzwerkfreigabe, UNC, NAS, Synology, SFTP, S3, Cloud, Backblaze, Wasabi, MinIO -->

Ohne eigenes Ziel landen die Sicherungen im eingebauten Ordner `data\backups`, also auf demselben Rechner. Das schützt nicht, wenn die Festplatte kaputtgeht. Lege deshalb mindestens ein Ziel auf einem anderen Gerät an. Mehrere Ziele werden alle bei jeder Sicherung beschrieben.

**Ziel hinzufügen** öffnet das Fenster:

![Ziel hinzufügen](img/de-backup-target.webp "Ein Ziel hat eine Art, einen Namen und die Zugangsdaten.")

| Art | Felder |
|---|---|
| **Ordner / Netzwerkfreigabe** | **Ordner:** ein Ordner auf dem Rechner (`D:\Sicherung`) oder eine Freigabe im Netz (`\\nas\backup\capypbx`). Das Konto, unter dem die Anlage läuft, braucht dort Schreibrechte. |
| **SFTP** | **Server**, **Port** (22), **Benutzer**, **Passwort** und/oder **Privater Schlüssel** (OpenSSH- oder PEM-Format), **Ordner auf dem Server**, **Server-Fingerabdruck**. Bleibt der Fingerabdruck leer, merkt sich die Anlage ihn bei der ersten Verbindung und prüft ihn danach jedes Mal. |
| **S3-Speicher** | **Endpunkt** (z. B. `s3.eu-central-1.amazonaws.com`), **Region**, **Bucket**, **Präfix** (Unterordner im Bucket), **Access Key**, **Secret Key**. Für MinIO und ähnliche Server **Bucket im Pfad** einschalten. |

**Ziel benutzen** schaltet ein Ziel vorübergehend ab, ohne es zu löschen. Gespeicherte Passwörter und Schlüssel werden nicht wieder angezeigt; leer lassen behält sie.

**Testen** prüft die Verbindung und meldet, wie viele Sicherungen dort schon liegen. **Dateien** zeigt die Sicherungen am Ziel, mit **Herunterladen** und **Wiederherstellen**. Wird ein Ziel entfernt, bleiben die Dateien dort liegen.

## Jetzt sichern und Ergebnis prüfen {#jetzt}
<!-- keywords: manuell sichern, Backup jetzt, fehlgeschlagen, teilweise -->

**Jetzt sichern** macht sofort eine Sicherung, zum Beispiel vor einem Update. Die Liste **Letzte Sicherungen** zeigt jeden Lauf mit Zeitpunkt, Auslöser (nach Zeitplan oder von Hand), Größe und Status:

- **Erfolgreich:** alle Ziele haben die Datei.
- **Teilweise:** mindestens ein Ziel hat nicht geklappt. Unter **Ergebnis** steht, welches und warum.
- **Fehlgeschlagen:** kein Ziel war erreichbar.

Details stehen auch im [Protokoll](logs) im Bereich `backup`.

## Wiederherstellen {#wiederherstellen}
<!-- keywords: Restore, zurückspielen, einspielen, Umzug, neuer Rechner, Server wechseln, before-restore -->

Du kannst eine Sicherung aus einem Ziel (über **Dateien**) oder eine heruntergeladene Datei (**Wiederherstellen → Datei hochladen**) einspielen.

1. Wähle die Sicherung. Ist sie verschlüsselt, fragt die Anlage nach dem Passwort.
2. Die Anlage zeigt zuerst den **Inhalt**: Version, Erstellungszeit, und wie viele Nebenstellen, Gruppen, Trunks, Nachrichten usw. darin sind. Noch ist nichts verändert.
3. **Jetzt wiederherstellen.** Die Anlage startet neu und übernimmt dabei die Sicherung. Laufende Gespräche werden getrennt.

Der bisherige Stand geht nicht verloren: Er liegt danach im Ordner `data\before-restore-<Datum-Uhrzeit>`. Wenn etwas nicht stimmt, kannst du ihn von Hand zurückkopieren.

> [!TIP]
> **Umzug auf einen neuen PC:** Auf dem neuen PC die Anlage starten, als `admin` anmelden, unter Sicherungen die Datei hochladen und wiederherstellen. Danach gelten wieder alle alten Benutzer und Passwörter. Gib dem neuen PC die IP-Adresse des alten, dann finden auch die Telefone die Anlage ohne weitere Änderung.
