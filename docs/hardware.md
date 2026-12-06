# Hardware guide

*Deutsche Fassung: [hardware.de.md](hardware.de.md)*

How to build the LED strip in front of an MMU3's spools and set up its WLED controller. The extension itself only sends colours; everything on this page happens before you install it.

Tested with: ESP32 DevKit V1, SK6812 RGBW strip with 144 LEDs/m (5 V), USB power supply 5 V / 2.4 A, WLED 16, Prusa CORE One with MMU3. Other parts work the same way; the numbers below tell you what to check.

> Work only with the power off when you solder, plug or unplug anything. A 5 V strip is safe to touch, but a short circuit can damage the controller, the strip or the power supply.

## 1. Parts

| Part | What to look for |
|---|---|
| Controller | Any ESP32 board WLED supports, for example an ESP32 DevKit V1. A ready-made WLED controller with screw terminals saves soldering. |
| LED strip | Addressable, **5 V**: SK6812 **RGBW** (recommended: a real white LED next to red, green and blue) or WS2812B/SK6812 RGB. 60 or 144 LEDs per metre. |
| Power supply | 5 V, at least 2 A for one strip of up to about 75 LEDs. A USB charger works. |
| Cables | 0.5 mm² (AWG 20) or thicker for 5 V and GND, any thin wire for the data line. Optionally a connector cable that matches the strip. |
| Resistor | 220–470 Ω for the data line. |
| Optional | Electrolytic capacitor 470–1000 µF (6.3 V or more) across 5 V and GND at the strip; aluminium profile with diffuser; level shifter 74AHCT125 if the strip flickers (see troubleshooting). |

## 2. Size the strip

1. Measure the row of spools: from the outer edge of slot 1 to the outer edge of slot 5, buffers included if they sit between the spools.
2. LEDs = length × density. One LED is about 16.7 mm at 60 LEDs/m and about 6.9 mm at 144 LEDs/m.
3. Cut the strip **only at the marked cut lines** and keep the end with the input (the arrows on the strip point away from it).

| Row of spools | 60 LEDs/m | 144 LEDs/m |
|---|---|---|
| 42 cm | about 25 | about 60 |
| 52 cm | about 31 | about 75 |

Count the LEDs after cutting (see step 6). One LED more or less does not matter; the extension shares the LEDs among the five slots.

## 3. Power

A strip draws much more at full white than the extension ever asks for, so the limit in WLED (step 5) matters more than the power supply's label.

| Strip | Full white, worst case | Typical with the extension |
|---|---|---|
| 60 LEDs, 144/m RGBW | roughly 2–3 A | well under 1 A |
| 75 LEDs, 144/m RGBW | roughly 3–4 A | well under 1 A |

- Set WLED's current limit a little below what the power supply delivers, for example **2000 mA for a 2.4 A supply**.
- Do **not** power the strip through the ESP32's 5 V pin or its USB port. Feed the strip directly from the power supply.
- Strips of this length need power at one end only. If the far end looks yellowish at higher brightness, feed 5 V and GND in at the other end too.

## 4. Wiring

Two ways that both work. All grounds must be connected.

**A) One USB power supply for strip and controller (Y cable)**

```
USB power supply ──► USB-C socket with leads
                       ├─ 5V / GND ──► strip 5V / GND
                       └─ 5V / GND ──► USB-C plug with leads ──► ESP32 USB port
ESP32 GPIO16 ── 220–470 Ω ──► strip DIN
```

The strip's current does not flow through the ESP32, and ground is shared through the USB cable. The ESP32 then has no free USB port, so a computer and the power supply cannot feed it at the same time; unplug the Y cable to flash it.

Measure the polarity with a multimeter before you plug in the ESP32: the colours of cheap leads are not reliable. A USB-C socket without 5.1 kΩ resistors on CC1/CC2 delivers no power from a USB-C charger with a C-to-C cable; use a USB-A charger or USB-A-to-C cable then.

**B) Separate 5 V power supply**

```
5 V supply + ──► strip 5V
5 V supply − ──► strip GND ──► ESP32 GND
ESP32 GPIO16 ── 220–470 Ω ──► strip DIN
(ESP32 powered by USB, or by VIN from the same supply)
```

Notes for both:

- **Data pin:** GPIO16 is WLED's default on an ESP32 and is labelled **RX2** on many DevKit V1 boards. Avoid GPIO2 (on-board LED, boot pin).
- Put the resistor close to the strip and keep the data line short (under about 30 cm).
- Before the first power-on, measure that 5 V and GND are not shorted.
- Insulate every joint with heat-shrink tubing and give the cables strain relief.

## 5. WLED

1. **Flash:** open the WLED web installer (install.wled.me) in Chrome or Edge, connect the ESP32 with a USB *data* cable and install. If the computer does not see the board, install the driver for the board's USB chip (CP2102 or CH340, printed next to the USB port); if flashing does not start, hold BOOT while it connects.
2. **Network:** join the `WLED-AP` network the controller opens and enter your Wi-Fi.
3. **Config → LED Preferences:**
   - LED type: **SK6812 RGBW** (or WS281x for an RGB strip), colour order **GRB**.
   - Length: the number of LEDs, data GPIO: **16**.
   - Current limiter: on, maximum current as in step 3.
   - **White management → Auto-calculate white channel: None** (RGBW strips). Any other mode makes WLED compute the white channel itself and overwrite the white the extension sends: pure white then stays dark.
4. **Segments:** keep **one segment (segment 0) over the whole strip**. The extension paints LED ranges inside segment 0.
5. **Protect the controller** (WLED's API has no login):
   - Give it a fixed address (DHCP reservation in your router).
   - Config → Security & Updates: settings PIN, OTA lock with a password.
   - Config → WiFi Setup: your own password for the WLED access point.
   - Keep it in your home network, not in a guest or public network.

## 6. Test before mounting

Check the colours and the length with plain HTTP requests. Replace `wled-spools.local` with your controller's name or address.

**Colours (60 LEDs, five slots of 12):** slot 1 white channel, slot 2 mixed white, slot 3 green, slot 4 white channel, slot 5 red.

```bash
curl -s -X POST http://wled-spools.local/json/state -H 'Content-Type: application/json' \
  -d '{"on":true,"bri":80,"seg":{"id":0,"i":[0,12,[0,0,0,255],12,24,[255,255,255,0],24,36,[0,255,0,0],36,48,[0,0,0,255],48,60,[255,0,0,0]]}}'
```

- Blocks mixed up or flickering colours → wrong LED type or colour order.
- Slots 1 and 4 dark but slot 2 white → white management is not "None".

**Length (60 LEDs configured):** all LEDs off, then the first LED green, every fifth LED white and LED 60 red. Count what you see. For another length, change the last range and the white marks.

```bash
curl -s -X POST http://wled-spools.local/json/state -H 'Content-Type: application/json' \
  -d '{"on":true,"bri":80,"seg":{"id":0,"i":[0,60,[0,0,0,0],0,1,[0,255,0,0],4,5,[0,0,0,255],9,10,[0,0,0,255],14,15,[0,0,0,255],19,20,[0,0,0,255],24,25,[0,0,0,255],29,30,[0,0,0,255],34,35,[0,0,0,255],39,40,[0,0,0,255],44,45,[0,0,0,255],49,50,[0,0,0,255],54,55,[0,0,0,255],59,60,[255,0,0,0]]}}'
```

No red LED at the end → the strip is shorter than configured; set the number of LEDs in WLED and in the extension to what you counted. Note which end slot 1 is on (the input end): if slot 1 of the MMU is at the other end, tick **Slot 1 at the far end** in the "Spool lights" card on that printer's Printer tab.

## 7. Mounting

- Run the strip along the front edge below or behind the spools, so each spool sits above its part of the strip.
- An aluminium profile with a diffuser spreads the light evenly, carries heat away and holds better than the strip's adhesive alone.
- **Enclosed printers:** keep the controller and the power supply outside the enclosure. The strip's adhesive and the LEDs have a limited temperature range (check the strip's data sheet); fix the strip mechanically if it gets warm.
- Keep the strip and its cables away from moving parts, the filament path and the PTFE tubes.

## 8. Troubleshooting

| What you see | Likely cause | What to do |
|---|---|---|
| Nothing lights up | No power, data on the wrong end or pin, missing common ground | Check 5 V at the strip, DIN at the input end, GPIO in WLED, ground between ESP32 and strip |
| Random colours or flicker | Data signal too weak or noisy | Shorter data line, resistor near the strip, common ground; if it persists, a 74AHCT125 level shifter |
| White is dark, colours work | White management not "None" | Set Auto-calculate white channel to None |
| Colours wrong (red shows green) | Colour order | Try GRB, RGB, … in LED Preferences |
| Last LEDs stay dark | Strip shorter than configured, or limit too low | Count LEDs (step 6), check the current limit |
| Far end yellowish | Voltage drop | Lower brightness or feed 5 V/GND at both ends |
| Controller resets when bright | Power supply too weak | Lower the current limit or use a stronger supply |
