# Moxy

Windows 11 BLE discovery and experimental cat-printer PNG printing in Go, using `tinygo.org/x/bluetooth` and WinRT. Intended for MoxiPrinter / TJ54395 / WalkPrint. **The printer's actual protocol has not yet been verified.** Scanning and inspection do not filter names or service UUIDs and do not request Windows pairing.

## Build on Windows

Install Go 1.26 or newer and enable the laptop's Bluetooth radio. No TinyGo compiler, C compiler, printer driver, or Windows pairing step is required.

```powershell
go mod download
go test ./...
go build -o moxy.exe .
.\moxy.exe --help
```

The supplied `moxy.exe` is a Windows amd64 build. Run it from PowerShell; double-clicking will only briefly show help. All code comments are in English.

## 1. Discover first

Turn the printer on, close WalkPrint and disconnect it from the phone (turn phone Bluetooth off temporarily if needed). Keep it near the laptop.

```powershell
.\moxy.exe scan | Tee-Object scan.txt
.\moxy.exe scan --duration 30s
.\moxy.exe inspect AA:BB:CC:DD:EE:FF | Tee-Object inspect.txt
```

Scan defaults to 15 seconds and prints every advertisement delivered by Windows, including duplicate reports and empty names, with address, RSSI, advertised service UUIDs and manufacturer company IDs/data in hex. Empty fields mean Windows did not report them. The library may merge advertising and scan-response fields. This is not a raw radio capture and cannot discover a device that is not advertising. Compare scans with the printer off and on. A rotating address may change after power cycling.

Inspect connects to the supplied address and discovers all services and all characteristics, showing read, write, write-without-response, notify, indicate and the raw property mask. It continues past individual service failures and exits with an error for an incomplete dump. No characteristic values are written by inspect.

## 2. Print a short image

### Observed MOXI PRINTER variant

The user's on/off scan identified `MOXI PRINTER` at `00:00:00:06:19:00`, advertising AF30. A successful inspection found service `49535343-fe7d-4ae5-8fa9-9fafd205e455`, write characteristic `49535343-8841-43f4-a8d4-ecbe34729bb3`, and notify characteristic `49535343-1e4d-4bd9-ba61-23c647249616`. The helper `print-moxi.cmd` uses these observed values and accepts an optional PNG filename (default: test-pattern.png). These UUIDs establish the transport only; the cat-printer command protocol remains unverified on this variant.

Connections now wait up to 30 seconds and retry a connection timeout once after a 2-second pause. No print job is automatically resent. Keep the printer awake and disconnect phone Bluetooth before retrying. Ctrl+C cancels the retry; an in-flight WinRT connection can still take up to its timeout to return.

```powershell
.\moxy.exe print receipt.png --address AA:BB:CC:DD:EE:FF --debug
.\moxy.exe print receipt.png --width 384 --energy 12288 --dither
.\moxy.exe print receipt.png --address AA:BB:CC:DD:EE:FF --bit-order msb
.\moxy.exe print receipt.png --dry-run > packets.txt
.\moxy.exe print test-pattern.png --address AA:BB:CC:DD:EE:FF --debug
```

Without `--address`, print scans for 15 seconds and requires exactly one device with the exact name `MoxiPrinter`; use `--name` to override. This print-only selection does not restrict `scan` or `inspect`.

Default width is **384 dots** (48 bytes per row), appropriate for the reported 57 mm roll / approximately 48 mm printable head. Width 576 is available for a physically wider head; it is not an improvement on a 384-dot printer. Height preserves aspect ratio. Nearest-neighbor scaling preserves monochrome receipt edges; alpha is composited on white. Threshold is 128; `--dither` enables Floyd–Steinberg error diffusion. One bits mean black, with LSB-first packing by default. `--invert` flips polarity.

```powershell
.\moxy.exe print receipt.png --address AA:BB:CC:DD:EE:FF `
  --service ae30 --write-char ae01 --notify-char ae02 `
  --write-mode auto --chunk 20 --delay 10ms --feed 96
```

UUIDs accept four hexadecimal digits (optionally `0x`) or full 128-bit UUIDs. `--notify-char none` explicitly disables notifications if the device has no appropriate characteristic. Changing UUIDs changes the transport endpoint, **not the packet protocol**.

`--write-mode auto` prefers write-without-response, falling back to write with response based on reported properties. You can explicitly select `response` or `without-response`. Chunk size defaults to a conservative 20 bytes and is capped at negotiated ATT MTU minus 3; MTU query failure falls back to 23. Delay defaults to 10 ms after each chunk. The program checks for short writes and stops on errors. Known AE pause/resume notifications are reassembled and honored, with a 30-second pause timeout. Other notifications are logged with `--debug`, not interpreted as success or error. Ctrl+C cancels scanning and sending; an in-flight WinRT call may finish before cancellation is observed.

`--debug` anywhere on the command line logs each complete outgoing packet, each BLE write chunk and incoming notification in hex. `--dry-run` needs no Bluetooth and dumps complete packets. A successful command means bytes were sent, not that paper printed correctly. Long receipts use memory for the decoded PNG and packed rows; input is limited to 100 million pixels and output to 200,000 rows.

## Protocol

### Experimental ESC/POS alternative

The observed MOXI unit accepted the full cat-protocol job over BLE but produced no movement or output. This does not prove its command protocol. A [WalkPrint/YHK implementation with the same service and write UUID](https://github.com/joshmcarthur/yhk-mini-printer) documents ESC/POS raster instead. Try `print-moxi-escpos.cmd` after power-cycling and disconnecting the phone. It uses `--protocol escpos --bit-order msb --chunk 56 --delay 30ms`, preserving the observed UUIDs. The 56-byte row command fits the previously reported MTU of 512; the transport still caps chunks to the current MTU minus 3.

ESC/POS mode sends ESC @ followed by one GS v 0 raster command per row (MSB-first recommended, one means black). Trailing feed uses blank raster rows, so `--feed` remains in dots. It does not send cat energy, quality, speed, lattice or CRC commands. There is a 300 ms delay after initialization. Notifications are logged but no ESC/POS status decoding or flow control is implemented. No physical success is claimed until tested.

If standard ESC/POS is also silent, the separate `yhk` mode adds the `1D 49 F0 19` startup sequence documented by [reneezmp/yhk-ble-printer](https://github.com/reneezmp/yhk-ble-printer). That project used a different write characteristic on its device; our helper retains the characteristic actually discovered on MOXI. Invoke `print-moxi-escpos.cmd test-pattern.png yhk` to explicitly test it after a power cycle. Neither mode is selected automatically and failed jobs are never resent automatically. `--protocol cat` remains the general CLI default.

Default service AE30, write AE01, notification AE02. Frame:

```text
51 78 | command | 00 | payload-length | 00 | payload | CRC8(payload) | FF
```

CRC-8 uses polynomial 0x07, initial value 0, no reflection or final XOR. Payloads are at most 255 bytes. Sequence: A3 state/start; A4 quality/DPI byte (default 50); AF little-endian energy (default 0x3000); BE apply energy; BD speed (default 8); A6 lattice start; one A2 raw bitmap packet per row; A6 lattice end; A1 little-endian trailing feed (default 96 dots). A4 semantics vary by model and should not be treated as a guaranteed quality scale. `--quality`, `--speed`, `--energy`, and `--feed` expose these values. Numeric flags accept decimal or `0x` hexadecimal.

The framing and command constants follow [NaitLee/Cat-Printer commander.py](https://github.com/NaitLee/Cat-Printer/blob/main/printer_lib/commander.py), whose header dedicates that file to CC0. The BLE implementation uses [Go Bluetooth](https://github.com/tinygo-org/bluetooth), pinned in go.mod/go.sum.

## If nothing prints or output is garbage

1. **No scan result:** charge/wake and power-cycle the printer, disconnect WalkPrint, check laptop Bluetooth, then compare on/off scans. Empty names are included. If phone BLE discovery also sees nothing, investigate advertising mode or whether this variant uses Bluetooth Classic. No application filter can fix absent BLE advertising.
2. **Connection/service failure:** rescan for the current address, close other printer clients, inspect again. Do not guess AE UUIDs when the dump shows something different. WinRT connection attempts have a library timeout; GATT operations can still take time. Ctrl+C may not interrupt an in-flight WinRT operation.
3. **Writes succeed but no output:** check paper orientation and the lid, then try the actual writable characteristic and the write mode it supports. If AE framing is not recognized, capture a short known-good WalkPrint print using Android Bluetooth HCI snoop logs and Wireshark, comparing services, initialization, packets, checksums and notifications. UUID overrides do not implement another protocol.
4. **Scrambled dots:** try `--bit-order msb`, then `--invert` if colors are reversed. Confirm 384-dot width and exactly 48 data bytes per raw row. Eight-dot groups reversed indicate bit order; skew/line wrapping points to row width, padding, row headers or a different raster command.
5. **Missing lines or stops mid-receipt:** retain 20-byte chunks and try `--delay 30ms` or `50ms`; compare notifications. This implements only known AE flow control. Unknown buffer/status messages may need protocol-specific handling.
6. **Compression:** this sends uncompressed A2 rows only. Some variants require compressed runs, row prefixes, different framing or a newer initialization sequence. Capture and implement the verified variant; toggling bit order cannot repair compression mismatch.
7. **Faint/dark output:** first verify paper side, charge and width. Start with energy 12288 and modest changes (for example 14000), testing a short pattern. Energy units/limits are model dependent; do not jump to the maximum. Speed affects heat time; lower BD values mean faster movement in the reference protocol. Dithering helps gray images but is usually unnecessary for black/white receipts.

Keep scan/inspect logs locally: they contain nearby Bluetooth identifiers. Share only the printer's relevant entries when requesting protocol help.

## Verification

`go test ./...` checks CRC/frame vectors, command order, energy endianness, transparent backgrounds, resizing, bit order, inversion, dithering and CLI validation. `go vet ./...` checks the code. Actual MoxiPrinter printing requires testing with the physical printer; neither dry-run nor unit tests establish compatibility.

The included 384 x 96 test pattern has a border, eight-dot bars, single-dot stripes, and a gray ramp. GitHub Actions builds and tests on Windows and provides a downloadable executable artifact. Initial local verification on 2026-12-05 passed the tests and vet; a real 15-second BLE scan received 38 advertisements, including unnamed devices, but none named MoxiPrinter. Inspection and physical printing remain unverified on this model.
