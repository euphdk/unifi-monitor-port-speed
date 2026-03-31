# UniFi Port Speed Watcher

Small Go tool that monitors a specific UniFi switch port and prints an alert to stderr when the link is FE (100 Mbps).

## Disclaimer

This is a vibecoded tool. Treat it as an unofficial utility and review, test, and adapt it before relying on it in production or critical environments.

The monitor tracks transitions and alerts when:

- initial observed state is FE
- previous state was GBE or unknown, and current state is FE

It also prints an informational recovery line when FE returns to GBE.

## Build

```bash
go build ./cmd/unifi-port-watch
```

## Configuration

Set these environment variables:

- `UNIFI_BASE_URL` (required), example: `https://udm.local`
- `UNIFI_USERNAME` (required)
- `UNIFI_PASSWORD` (required)
- `UNIFI_DEVICE_MAC` (required), target switch MAC
- `UNIFI_PORT_IDX` (required), numeric port index
- `UNIFI_SITE` (optional), default: `default`
- `POLL_INTERVAL` (optional), Go duration format, default: `15s`
- `VERBOSE` (optional), `true`/`1`/`yes` to print every observed poll result
- `INSECURE_SKIP_TLS_VERIFY` (optional), `true`/`1`/`yes` for self-signed certs

## Run

```bash
UNIFI_BASE_URL="https://udm.local" \
UNIFI_USERNAME="admin" \
UNIFI_PASSWORD="secret" \
UNIFI_DEVICE_MAC="aa:bb:cc:dd:ee:ff" \
UNIFI_PORT_IDX="5" \
POLL_INTERVAL="15s" \
VERBOSE="true" \
INSECURE_SKIP_TLS_VERIFY="true" \
go run ./cmd/unifi-port-watch
```

## Notes

- The client auto-detects UniFi API style (UniFi OS first, legacy fallback).
- Alerts are currently stderr-only.
- Port speed extraction handles common speed fields and string variants.
