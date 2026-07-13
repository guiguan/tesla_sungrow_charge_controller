# tesla-sungrow-charge-controller

Regulate a Tesla's home charging to soak up **surplus solar power** from a
Sungrow inverter. The controller reads exported power from the inverter over
**Modbus TCP** and commands the car through the **[Tessie](https://tessie.com)
API** — starting, stopping, and adjusting the charge current so the car draws
close to whatever the house is exporting, and only while parked at home.

## In action

<p align="center">
  <img src="docs/sungrow-power-curve.jpg" alt="Sungrow app power curve: PV, Grid and Load" width="45%">
  &nbsp;&nbsp;
  <img src="docs/tessie-charging-history.jpg" alt="Tessie charging history for the day" width="45%">
</p>

*Left — the Sungrow app's daily curve. When solar (PV, orange) exceeds house
load (yellow), the Grid trace (blue) dips below zero: that negative area is the
**excess power** the controller chases. Right — the resulting Tessie charging
sessions, which ramp up and pause to follow that surplus through the day.*

## How it works

Every poll cycle (default 30s) the controller:

1. Reads exported power from the Sungrow inverter — Modbus **input register
   5600**, interpreted as a signed 16-bit value and negated to yield exported
   watts. (This register is device-specific — see
   [Discovering the Modbus register for excess power](#discovering-the-modbus-register-for-excess-power).)
2. Fetches car state from Tessie (`GET /{vin}/state`): charging state, battery
   level, charge limit, charger voltage/current, valet mode, and GPS position.
3. **Geofences to home.** If `HOME_LATITUDE`/`HOME_LONGITUDE` are set, it only
   acts when the car is within 50 m of home (Haversine distance). Leave them
   unset (or `0.0`) to act regardless of location.
4. Skips the cycle if valet mode is on or the charger is disconnected.
5. Computes a target charge power:
   `target = current_charge_power + clamp(exported − PowerBuffer, −MaxDrop, +MaxClimb)`,
   and tracks a 5-minute rolling average of that target.
6. **Starts** charging when idle, the average exceeds `MinAvgPowerToStart`, and
   the battery is below its charge limit. **Stops** when charging and the
   average falls to `MinAvgPowerToContinue` or below.
7. Sets the charging current via Tessie `set_charging_amps` (single-phase 230 V
   assumed).

Structured JSON logs are emitted via zerolog; the process exits cleanly on
SIGINT/SIGTERM.

## Configuration

Configuration is via environment variables.

| Variable            | Required | Default            | Description                                    |
| ------------------- | -------- | ------------------ | ---------------------------------------------- |
| `TESLA_VIN`         | yes      | —                  | Vehicle VIN used in Tessie API paths.          |
| `TESSIE_AUTH_TOKEN` | yes      | —                  | Tessie API bearer token.                       |
| `MODBUS_HOSTPORT`   | yes      | `127.0.0.1:502`    | `host:port` of the Sungrow Modbus TCP gateway. |
| `HOME_LATITUDE`     | no       | `0.0`              | Home latitude for the 50 m geofence.           |
| `HOME_LONGITUDE`    | no       | `0.0`              | Home longitude for the 50 m geofence.          |

The following tunables have in-code defaults and are **not** currently
environment-overridable: poll interval (30s), power buffer (500 W), max
climb/drop per step (5000 W each), and start/continue average thresholds
(800 W each).

## Discovering the Modbus register for excess power

The controller reads a single Modbus **input register** (default `5600`) and
negates its signed value to get exported (excess) watts. The correct register
and its sign convention vary by Sungrow model, meter, and firmware, so verify it
for your setup before relying on it.

The default lives in [`modbus.go`](modbus.go):

```go
const modbusRegisterExcessPower = 5600
// ...
regs, _ := client.ReadRegisters(modbusRegisterExcessPower, 1, modbus.INPUT_REGISTER)
return -float64(int16(regs[0])), nil // negate: positive result == exporting
```

To find the right register for your inverter:

1. **Get your inverter's Modbus map.** Sungrow publishes a "Modbus communication
   protocol" document per series. The community register maps in
   [SunGather](https://github.com/bohdan-s/SunGather) and
   [mkaiser/Sungrow-SHx-Inverter-Modbus-Home-Assistant](https://github.com/mkaiser/Sungrow-SHx-Inverter-Modbus-Home-Assistant)
   are good cross-references. Look for a register that represents **grid/meter
   power** or **export power** — one that swings negative when you feed the grid.

2. **Watch the live value while exporting.** With the sun up and little house
   load, the inverter app's Grid curve dips below zero (the blue trace above).
   Read candidate registers live and find the one that tracks it. Using
   [`mbpoll`](https://github.com/epsilonrt/mbpoll):

   ```bash
   # -t 3 = input registers. mbpoll is 1-based, so read 5601 for register 5600.
   mbpoll -a 1 -t 3 -r 5601 -c 1 -1 sungrow-inverter.local
   # scan a small range to compare candidates:
   mbpoll -a 1 -t 3 -r 5601 -c 10 -1 sungrow-inverter.local
   ```

3. **Mind the addressing offset.** This project uses
   [`simonvetter/modbus`](https://github.com/simonvetter/modbus), which addresses
   registers **0-based**. Vendor docs and `mbpoll` are usually **1-based**, so a
   register documented as `5601` is `5600` here. Off-by-one is the most common
   mistake.

4. **Check the sign.** The controller computes `-int16(value)`. If your register
   is positive when **importing** from the grid, negating gives
   positive-when-exporting (what we want). If it is already positive when
   **exporting**, drop the negation. Confirm the resulting "excess" is positive
   while the app shows export.

5. **Apply it.** Edit `modbusRegisterExcessPower` in `modbus.go` (and the sign in
   `fetchExcessPower` if needed), then `make build` / `make publish`. The register
   is a compile-time constant today; it is intentionally not env-configurable.

> `MODBUS_HOSTPORT` must point at a Modbus **TCP** endpoint — typically the
> inverter's built-in port `502`, a WiNet-S dongle, or a separate Modbus-TCP
> gateway.

## Assumptions & caveats

- Sungrow exported-power register is **5600** (input register), read as a signed
  int16 and negated. Verify against your inverter's Modbus map (above).
- Single-phase **230 V** is assumed for the watts↔amps conversion (AU grid).
- The home geofence radius is **50 m**.

## Develop

Requires Go (see `go.mod`).

```bash
make run     # run locally, reading config from the current shell environment
make build   # build ./build/tesla-sungrow-charge-controller
make test    # go test ./...
```

## Build the container image

Image builds use [Dagger](https://dagger.io) (the Dagger CLI must be installed).

```bash
make image     # build and open an interactive shell in the image (inspect)
make publish   # build and push to ghcr.io/guiguan/tesla-sungrow-charge-controller:latest
```

Build for a different architecture by passing `--platform` through Dagger, e.g.
`dagger call build --src . --platform linux/arm64 publish --address <addr>`.

## Deploy to Kubernetes

```bash
cp k8s/secret.example.yaml k8s/secret.yaml
# edit k8s/secret.yaml with your real values (it is gitignored)
make deploy    # kubectl apply namespace + secret + deployment
make undeploy  # delete the namespace
```

## License

[MIT](LICENSE) © 2026 Guan Gui
