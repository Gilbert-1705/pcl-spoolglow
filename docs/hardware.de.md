# Hardware-Anleitung

*English version: [hardware.md](hardware.md)*

So baust du den LED-Streifen vor den Spulen einer MMU3 und richtest den WLED-Controller ein. Die Erweiterung schickt nur Farben; alles auf dieser Seite passiert, bevor du sie installierst.

Getestet mit: ESP32 DevKit V1, SK6812-RGBW-Streifen mit 144 LEDs/m (5 V), USB-Netzteil 5 V / 2,4 A, WLED 16, Prusa CORE One mit MMU3. Andere Teile funktionieren genauso; die Zahlen unten sagen, worauf du achten musst.

> Löten, Stecken und Abziehen nur ohne Strom. Ein 5-V-Streifen ist ungefährlich zum Anfassen, aber ein Kurzschluss kann Controller, Streifen oder Netzteil beschädigen.

## 1. Teile

| Teil | Worauf achten |
|---|---|
| Controller | Ein ESP32-Board, das WLED unterstützt, zum Beispiel ESP32 DevKit V1. Ein fertiger WLED-Controller mit Schraubklemmen erspart das Löten. |
| LED-Streifen | Adressierbar, **5 V**: SK6812 **RGBW** (empfohlen: echte weiße LED neben Rot, Grün, Blau) oder WS2812B/SK6812 RGB. 60 oder 144 LEDs pro Meter. |
| Netzteil | 5 V, mindestens 2 A für einen Streifen bis etwa 75 LEDs. Ein USB-Ladegerät geht. |
| Kabel | 0,5 mm² (AWG 20) oder dicker für 5 V und GND, beliebig dünn für die Datenleitung. Optional ein passendes Stecker-Kabel für den Streifen. |
| Widerstand | 220–470 Ω für die Datenleitung. |
| Optional | Elko 470–1000 µF (ab 6,3 V) zwischen 5 V und GND am Streifen; Alu-Profil mit Diffusor; Pegelwandler 74AHCT125, falls der Streifen flackert (siehe Fehlersuche). |

## 2. Streifen bemessen

1. Spulenreihe messen: von der Außenkante von Slot 1 bis zur Außenkante von Slot 5, Buffer zwischen den Spulen eingeschlossen.
2. LEDs = Länge × Dichte. Eine LED ist bei 60 LEDs/m etwa 16,7 mm breit, bei 144 LEDs/m etwa 6,9 mm.
3. Nur an den **markierten Schnittlinien** schneiden und das Ende mit dem Eingang behalten (die Pfeile auf dem Streifen zeigen davon weg).

| Spulenreihe | 60 LEDs/m | 144 LEDs/m |
|---|---|---|
| 42 cm | etwa 25 | etwa 60 |
| 52 cm | etwa 31 | etwa 75 |

Nach dem Schneiden die LEDs zählen (Schritt 6). Eine LED mehr oder weniger ist egal; die Erweiterung teilt die LEDs auf die fünf Slots auf.

## 3. Strom

Voll weiß zieht ein Streifen viel mehr, als die Erweiterung je verlangt. Deshalb zählt die Begrenzung in WLED (Schritt 5) mehr als die Angabe auf dem Netzteil.

| Streifen | Voll weiß, schlimmster Fall | Üblich mit der Erweiterung |
|---|---|---|
| 60 LEDs, 144/m RGBW | grob 2–3 A | deutlich unter 1 A |
| 75 LEDs, 144/m RGBW | grob 3–4 A | deutlich unter 1 A |

- Die Strombegrenzung in WLED etwas unter dem Netzteil einstellen, zum Beispiel **2000 mA bei 2,4 A**.
- Den Streifen **nicht** über den 5-V-Pin oder die USB-Buchse des ESP32 versorgen, sondern direkt aus dem Netzteil.
- Bei dieser Länge reicht Einspeisung an einem Ende. Wird das ferne Ende bei höherer Helligkeit gelblich, dort zusätzlich 5 V und GND einspeisen.

## 4. Verkabelung

Zwei Wege, beide funktionieren. Alle Massen müssen verbunden sein.

**A) Ein USB-Netzteil für Streifen und Controller (Y-Kabel)**

```
USB-Netzteil ──► USB-C-Buchse mit Kabel
                   ├─ 5V / GND ──► Streifen 5V / GND
                   └─ 5V / GND ──► USB-C-Stecker mit Kabel ──► USB-Buchse des ESP32
ESP32 GPIO16 ── 220–470 Ω ──► Streifen DIN
```

Der Strom des Streifens fließt nicht durch den ESP32, die Masse ist über das USB-Kabel verbunden. Der ESP32 hat dann keine freie USB-Buchse, also können Computer und Netzteil ihn nie gleichzeitig versorgen; zum Flashen das Y-Kabel abziehen.

Vor dem Anstecken des ESP32 die Polarität mit dem Multimeter messen: Auf die Farben billiger Kabel ist kein Verlass. Eine USB-C-Buchse ohne 5,1-kΩ-Widerstände an CC1/CC2 bekommt von einem USB-C-Ladegerät über ein C-auf-C-Kabel keinen Strom; dann ein USB-A-Ladegerät oder ein Kabel von USB-A auf USB-C nehmen.

**B) Eigenes 5-V-Netzteil**

```
Netzteil 5V + ──► Streifen 5V
Netzteil 5V − ──► Streifen GND ──► ESP32 GND
ESP32 GPIO16 ── 220–470 Ω ──► Streifen DIN
(ESP32 über USB oder über VIN aus demselben Netzteil)
```

Für beide gilt:

- **Datenpin:** GPIO16 ist der WLED-Standard beim ESP32 und auf vielen DevKit-V1-Boards mit **RX2** beschriftet. GPIO2 meiden (Board-LED, Boot-Pin).
- Den Widerstand nah am Streifen einsetzen, die Datenleitung kurz halten (unter etwa 30 cm).
- Vor dem ersten Einschalten messen, dass 5 V und GND nicht kurzgeschlossen sind.
- Jede Lötstelle mit Schrumpfschlauch isolieren, Kabel zugentlasten.

## 5. WLED

1. **Flashen:** Den WLED-Web-Installer (install.wled.me) in Chrome oder Edge öffnen, den ESP32 mit einem USB-*Daten*kabel anschließen und installieren. Erkennt der Computer das Board nicht, den Treiber für den USB-Chip des Boards installieren (CP2102 oder CH340, steht neben der USB-Buchse); startet das Flashen nicht, beim Verbinden BOOT gedrückt halten.
2. **Netz:** Mit dem WLAN `WLED-AP` des Controllers verbinden und das eigene WLAN eintragen.
3. **Config → LED Preferences:**
   - LED-Typ: **SK6812 RGBW** (oder WS281x bei RGB-Streifen), Farbreihenfolge **GRB**.
   - Länge: Anzahl der LEDs, Daten-GPIO: **16**.
   - Strombegrenzung: an, Höchststrom wie in Schritt 3.
   - **White management → Auto-calculate white channel: None** (RGBW-Streifen). In jedem anderen Modus berechnet WLED den Weiß-Kanal selbst und überschreibt das Weiß der Erweiterung: reines Weiß bleibt dann dunkel.
4. **Segmente:** **ein Segment (Segment 0) über den ganzen Streifen** behalten. Die Erweiterung setzt LED-Bereiche innerhalb von Segment 0.
5. **Controller absichern** (die WLED-API hat keine Anmeldung):
   - Feste Adresse (DHCP-Reservierung im Router).
   - Config → Security & Updates: Einstellungs-PIN, OTA-Sperre mit Passwort.
   - Config → WiFi Setup: eigenes Passwort für den WLED-Hotspot.
   - Im Heimnetz lassen, nicht im Gast- oder öffentlichen Netz.

## 6. Vor dem Montieren testen

Farben und Länge mit einfachen HTTP-Anfragen prüfen. `wled-spools.local` durch Name oder Adresse deines Controllers ersetzen.

**Farben (60 LEDs, fünf Slots à 12):** Slot 1 Weiß-Kanal, Slot 2 gemischtes Weiß, Slot 3 grün, Slot 4 Weiß-Kanal, Slot 5 rot.

```bash
curl -s -X POST http://wled-spools.local/json/state -H 'Content-Type: application/json' \
  -d '{"on":true,"bri":80,"seg":{"id":0,"i":[0,12,[0,0,0,255],12,24,[255,255,255,0],24,36,[0,255,0,0],36,48,[0,0,0,255],48,60,[255,0,0,0]]}}'
```

- Blöcke durcheinander oder flackernde Farben → falscher LED-Typ oder falsche Farbreihenfolge.
- Slots 1 und 4 dunkel, Slot 2 aber weiß → White management steht nicht auf „None“.

**Länge (60 LEDs eingestellt):** alle LEDs aus, dann die erste LED grün, jede fünfte weiß und LED 60 rot. Zählen, was leuchtet. Bei anderer Länge den letzten Bereich und die weißen Marken anpassen.

```bash
curl -s -X POST http://wled-spools.local/json/state -H 'Content-Type: application/json' \
  -d '{"on":true,"bri":80,"seg":{"id":0,"i":[0,60,[0,0,0,0],0,1,[0,255,0,0],4,5,[0,0,0,255],9,10,[0,0,0,255],14,15,[0,0,0,255],19,20,[0,0,0,255],24,25,[0,0,0,255],29,30,[0,0,0,255],34,35,[0,0,0,255],39,40,[0,0,0,255],44,45,[0,0,0,255],49,50,[0,0,0,255],54,55,[0,0,0,255],59,60,[255,0,0,0]]}}'
```

Keine rote LED am Ende → der Streifen ist kürzer als eingestellt; die gezählte Anzahl in WLED und in der Erweiterung eintragen. Merken, an welchem Ende Slot 1 liegt (Eingangsende): Liegt Slot 1 der MMU am anderen Ende, in der Karte „Spool lights“ auf dem Reiter „Printer“ dieses Druckers **Slot 1 am fernen Ende** ankreuzen.

## 7. Montage

- Den Streifen an der Vorderkante unter oder hinter den Spulen entlangführen, so dass jede Spule über ihrem Abschnitt sitzt.
- Ein Alu-Profil mit Diffusor verteilt das Licht gleichmäßig, leitet Wärme ab und hält besser als nur der Kleber des Streifens.
- **Drucker im Gehäuse:** Controller und Netzteil außerhalb des Gehäuses. Kleber und LEDs vertragen nur begrenzte Temperaturen (Datenblatt des Streifens prüfen); wird es warm, den Streifen mechanisch befestigen.
- Streifen und Kabel von beweglichen Teilen, dem Filamentweg und den PTFE-Schläuchen fernhalten.

## 8. Fehlersuche

| Beobachtung | Wahrscheinliche Ursache | Was tun |
|---|---|---|
| Nichts leuchtet | Kein Strom, Daten am falschen Ende oder Pin, keine gemeinsame Masse | 5 V am Streifen messen, DIN am Eingangsende, GPIO in WLED, Masse zwischen ESP32 und Streifen |
| Zufällige Farben oder Flackern | Datensignal zu schwach oder gestört | Kürzere Datenleitung, Widerstand nah am Streifen, gemeinsame Masse; hilft das nicht, Pegelwandler 74AHCT125 |
| Weiß dunkel, Farben gehen | White management nicht „None“ | Auto-calculate white channel auf None |
| Farben falsch (Rot zeigt Grün) | Farbreihenfolge | In LED Preferences GRB, RGB … ausprobieren |
| Letzte LEDs bleiben dunkel | Streifen kürzer als eingestellt oder Begrenzung zu niedrig | LEDs zählen (Schritt 6), Strombegrenzung prüfen |
| Fernes Ende gelblich | Spannungsabfall | Helligkeit senken oder 5 V/GND an beiden Enden einspeisen |
| Controller startet bei hoher Helligkeit neu | Netzteil zu schwach | Strombegrenzung senken oder stärkeres Netzteil |
