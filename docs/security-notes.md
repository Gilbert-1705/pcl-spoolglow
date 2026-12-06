# Security notes

For reviewers of `pcl-spoolglow`. What the module can reach, what it sends, what it stores and how inputs are checked.

## Permissions

- `permissions: [observe]`: read printers and follow their events. The module calls `core-device.list`, `core-device.get`, `core-bus.subscribe` and `core-access.check`, nothing else on the host.
- No `write_storage`. It never operates a printer.
- `needs: data`: one file in the module's data directory (see below).

## Routes and the browser part

The browser part (`ui/`) is a card on each printer's Printer tab and an overview on the extension's settings page. It talks only to the module's own routes (`openapi.json`):

| Route | What it does | Who |
|---|---|---|
| `GET /setup` | Numbers of the configured controllers, number of slots, the saved strips | strips of printers the person may observe |
| `GET /printers` | Name, model, connection, MMU slot and strip status | printers the person may observe |
| `PUT /printers` | Replaces the strips of the printers the person may observe | 403 if the body names any other printer |
| `PUT /printers/{id}` | Sets the strip of one printer; the other strips stay | 403 for a printer the person may not observe |
| `DELETE /printers/{id}` | Removes the strip of one printer; it goes dark | 403 for a printer the person may not observe |
| `POST /test` | Lights one slot of a saved strip for five seconds | 403 for a printer the person may not observe |

- Every printer is checked with `core-access.check` (`observe` on the device) for the person the host names as principal (`access.go`). A missing person, a missing device ID or a failing check denies (fail closed).
- `PUT /printers` keeps the strips of printers the person may not observe exactly as they are, so nobody changes or learns about another person's printers.
- Controller addresses never leave the server: the routes name controllers by number only. Error texts from the HTTP client are mapped to generic messages (`internal/wled.reason`) so no address reaches a log or an answer.
- Request bodies: at most 64 KiB, JSON only, unknown fields refused. Answers carry `X-Content-Type-Options: nosniff` and `Cache-Control: no-store`.
- Until `plugin.configure` has run the routes answer 503.

## Stored data

- `printers.json` in the module's data directory: per printer the device ID, the controller number and the strip layout. No addresses, no personal data.
- Written atomically (temporary file, `fsync`, rename) with mode 0600. Read at most 1 MiB; a damaged file is an error, not silently replaced.
- Checked on every write (`internal/store`): device ID pattern `^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`, the controller must be configured, the layout valid, no duplicate printer, no overlapping LED ranges on one controller, at most 64 printers.

## Outgoing connections (egress)

- One entry per controller: the options `controller_1` … `controller_8`, port 80, from the process.
- `internal/wled.Endpoint` accepts only `http://<host>[:80][/]`. It refuses other schemes, other ports, user info, a path, a query, a fragment and opaque URLs. The request always goes to `http://<host>:80/json/state`.
- The HTTP client (`internal/wled.NewClient`) follows no redirects, ignores proxy environment variables (a controller is in the local network), uses a 3-second timeout for dialling, headers and the whole request, and reads at most 64 KiB of an answer.
- The body is built with `encoding/json` from numbers only: LED indices, colour channels 0–255 and the brightness. No printer name, file name or other print data leaves the server.
- The addresses are set by the operator who installs the module. The module does not take addresses from printers, events or users; the browser part can only choose among the configured controllers by number.

## Inputs

- Options are checked in `internal/config` before the module starts working: brightness 1–255, idle brightness 0–255, colours `#rrggbb` (`idle_color` also `white`, `finished_color` also `off`), refresh 5 s–10 min. Invalid options make `plugin.configure` fail with a message that names the option.
- Strip layouts are bounded in `internal/layout`: at most 1000 LEDs per printer, first LED at most 4000, 1–16 slots.
- Printer state comes from the host. The module reads the tool tree with the SDK's `connectorapi.ReadTools`, the state word from `/state` and the chamber light from `/chamber/led_intensity` (used only if it is a number from 0 to 100). A slot number outside the strip lights nothing. A filament colour the printer reports is used only if it parses as `#rrggbb[aa]`.

## Logs

- The module logs to stderr, which the host collects: start, the number of saved strips, and when a controller stops or starts answering (once per change, with the device ID). Controller addresses are not logged.

## Known limits

- WLED's JSON API has no authentication. Anyone in the local network can change the colours. The README asks operators to set WLED's settings PIN and OTA lock and to keep the controller out of untrusted networks.
- Plain HTTP: colours travel unencrypted in the local network. They carry no sensitive data.
- The printer card lets every person who may observe a printer change that printer's strip. Prusa Connect Local has no finer right for this in v0.1.0-beta.3.
