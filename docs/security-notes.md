# Security notes

For reviewers of `pcl-spoolglow`. What the module can reach, what it sends and how inputs are checked.

## Permissions

- `permissions: [observe]`: read printers and follow their events. The module calls `core-device.list`, `core-device.get` and `core-bus.subscribe`, nothing else on the host.
- No `write_storage`, no data directory, no routes, no browser part. The module serves only `plugin.info`, `plugin.configure` and `plugin.shutdown`.
- It never operates a printer.

## Outgoing connections (egress)

- One entry per printer: the option `printer_<n>_wled`, port 80, from the process.
- `internal/wled.Endpoint` accepts only `http://<host>[:80][/]`. It refuses other schemes, other ports, user info, a path, a query, a fragment and opaque URLs. The request always goes to `http://<host>:80/json/state`.
- The HTTP client (`internal/wled.NewClient`) follows no redirects, ignores proxy environment variables (a controller is in the local network), uses a 3-second timeout for dialling, headers and the whole request, and reads at most 64 KiB of an answer.
- The body is built with `encoding/json` from numbers only: LED indices, colour channels 0–255 and the brightness. No printer name, file name or other print data leaves the server.
- The addresses are set by the operator who installs the module. The module does not take addresses from printers, events or users.

## Inputs

- Settings are checked in `internal/config` before the module starts working: brightness and white level 0–255, colour `#rrggbb`, refresh 5 s–10 min, LED counts and offsets bounded (`internal/layout`: at most 1000 LEDs per printer, first LED at most 4000, 1–16 slots), no duplicate printer, no overlapping LED ranges on one controller. Invalid settings make `plugin.configure` fail with a message that names the option, never its secret value (there are no secrets).
- Printer state comes from the host. The module reads the tool tree with the SDK's `connectorapi.ReadTools`; a slot number outside the strip lights nothing. A filament colour the printer reports is used only if it parses as `#rrggbb[aa]`.

## Logs

- The module logs to stderr, which the host collects: start, the number of configured printers, and when a controller stops or starts answering (once per change, with the printer name). Controller addresses are not logged; errors from `net/http` are unwrapped so the URL is not repeated.

## Known limits

- WLED's JSON API has no authentication. Anyone in the local network can change the colours. The README asks operators to set WLED's settings PIN and OTA lock and to keep the controller out of untrusted networks.
- Plain HTTP: colours travel unencrypted in the local network. They carry no sensitive data.
