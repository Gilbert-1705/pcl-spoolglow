# MMU Spool Lights für Prusa Connect Local

*English version: [README.md](README.md)*

Eine Erweiterung für [Prusa Connect Local](https://github.com/prusa3d/prusa-connect), den selbst betriebenen Prusa-Connect-Server. Sie zeigt an, von welcher Spule die MMU3 gerade druckt: Ein LED-Streifen vor den Spulen leuchtet am aktiven Slot farbig, an den übrigen Slots weiß. Den Streifen steuert ein [WLED](https://kno.wled.ge/)-Controller (zum Beispiel ein ESP32). Das Repository heißt `pcl-spoolglow`.

Stand: **frühe Entwicklung (0.1.0, nicht veröffentlicht)**. Gebaut gegen Prusa Connect Local **v0.1.0-beta.3**. Noch nicht am Drucker getestet.

## Funktionsweise

1. Die Erweiterung folgt allen Druckern über den Ereignisstrom von Prusa Connect Local. Der Drucker meldet, welcher MMU-Slot geladen ist; Prusa Connect Local hält das im Werkzeugbaum des Druckers.
2. Wechselt der Slot, schickt die Erweiterung die neuen Farben an den WLED-Controller des Druckers: aktiver Slot in `active_color` (oder in der Filamentfarbe, die der Drucker meldet), übrige Slots weiß in Stärke `idle_white`, LEDs zwischen den Slots aus.
3. Alle `refresh` werden alle Streifen neu gesetzt, damit ein neu gestarteter Controller wieder die Spulen zeigt.

Die Erweiterung liest nur den Druckerzustand. Sie steuert keinen Drucker.

## Voraussetzungen

- Prusa Connect Local v0.1.0-beta.3 oder neuer.
- Ein Drucker mit MMU3, der seinen aktiven Slot meldet (Ziel: Prusa CORE One mit MMU3).
- Ein WLED-Controller im selben Netz wie der Server, erreichbar per HTTP auf Port 80.
- Ein adressierbarer LED-Streifen (empfohlen SK6812 RGBW; WS281x/SK6812 RGB geht mit `white: mixed`).

## WLED einrichten

1. WLED auf den ESP32 flashen (zum Beispiel mit dem Web-Installer unter install.wled.me) und ins Netz bringen.
2. **LED Preferences:** LED-Typ und Farbreihenfolge des Streifens, Anzahl der LEDs, Datenpin und eine Strombegrenzung passend zum Netzteil.
3. Bei RGBW-Streifen **White management → Auto-calculate white channel auf „None“** stellen. In jedem anderen Modus berechnet WLED den Weiß-Kanal selbst und überschreibt das Weiß, das die Erweiterung schickt.
4. **Ein Segment (Segment 0) über den ganzen Streifen** behalten. Die Erweiterung setzt LED-Bereiche innerhalb von Segment 0.
5. Controller absichern: feste Adresse im Router, Einstellungs-PIN und OTA-Sperre (Config → Security & Updates), eigenes Passwort für den WLED-Hotspot (Config → WiFi Setup). Die WLED-API hat keine Anmeldung; jeder im Netz kann die Farben ändern.

Hinweise zur Hardware: den Streifen aus dem Netzteil versorgen, nicht über den 5-V-Pin des ESP32; Masse von Netzteil, Streifen und ESP32 verbinden; einen Widerstand von etwa 220–470 Ω nah am Streifen in die Datenleitung setzen.

## Installation

Die Erweiterung ist noch nicht veröffentlicht. Zum Ausprobieren einen Release-Ordner bauen und auf dem Server installieren:

```bash
make core       # holt den Quellbaum von Prusa Connect Local (Go-SDK) nach .core
make test
make release    # baut release/spoolglow/ und release/spoolglow-<version>.tar.gz
prusa-connect module add github.com/gilbert-1705/pcl-spoolglow@0.1.0 -from release/spoolglow -approve
```

## Einstellungen

Bis zu vier Drucker. Ein Eintrag mit leerem `printer_<n>` wird nicht genutzt. Die Beschreibungen in Prusa Connect sind englisch; die Bedeutung steht in der Tabelle der [englischen README](README.md#settings).

Die fünf Slots teilen sich die LEDs, die nach den Lücken übrig bleiben, so gleichmäßig wie möglich. Beispiel: 59 LEDs ohne Lücken ergeben Slots mit 12, 12, 12, 12 und 11 LEDs.

## Netz und Sicherheit

- Die einzigen Verbindungen außerhalb von Prusa Connect sind HTTP-Anfragen an die WLED-Controller aus `printer_<n>_wled` (in `module.yaml` unter `egress` angegeben). Gesendet werden LED-Positionen, Farben und Helligkeit, keine Druckdaten.
- Adressen mit anderem Schema, Port, Benutzer, Pfad oder Query werden abgelehnt. Weiterleitungen werden nicht verfolgt, Proxy-Einstellungen ignoriert, jede Anfrage bricht nach 3 Sekunden ab.
- Details für Prüfer: [docs/security-notes.md](docs/security-notes.md). Schwachstellen melden: [SECURITY.md](SECURITY.md).

## Grenzen und Pläne

- Die nächste Spule blinkt vor einem Wechsel noch nicht. Der Drucker meldet den nächsten Slot nicht; er muss aus dem G-Code gelesen werden.
- Einstellungen sind vorerst einfache Optionen; geplant ist eine Einstellungsseite mit Vorlagen und Testknopf.
- Höchstens vier Drucker, weil jede Controller-Adresse als eigener Egress-Eintrag angegeben ist.

## Lizenz

MIT, siehe [LICENSE](LICENSE).
