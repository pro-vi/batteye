# batteye

Terminal battery monitor for macOS Apple Silicon. Shows real-time per-app power attribution, what-if analysis, and historical reports.

## Features

- **Live dashboard** — per-app CPU%, estimated watts, and battery cost
- **What-if analysis** — select apps to see projected battery impact if closed
- **Background logging** — daemon mode records to SQLite for historical analysis
- **Report mode** — query 24h/7d drain history, top energy consumers, health trends

## Requirements

- macOS with Apple Silicon (M1/M2/M3/M4)
- Go 1.23+
- Root privileges for live/daemon mode (powermetrics requires sudo)

## Install

```bash
go build -o batteye .
```

## Usage

```bash
# Live dashboard (requires sudo)
sudo ./batteye

# Background logger
sudo ./batteye --daemon

# Report (no sudo needed)
./batteye report
./batteye report --window 7d
./batteye report --from 2024-01-01T00:00:00Z --to 2024-01-02T00:00:00Z
```

## Keys

| Key | Action |
|-----|--------|
| `j/k` | Navigate up/down |
| `space` | Select app for what-if |
| `s` | Cycle sort (watts/cpu/name) |
| `a` | Select/deselect all |
| `tab` | Cycle panels |
| `q` | Quit |
| `?` | Help |

## Architecture

```
collector/     powermetrics + ioreg + pmset parsing
model/         aggregation, prediction, report generation
store/         SQLite persistence with 30-day retention
tui/           Bubble Tea panels (bubbles/table)
theme/         Tokyo Night color palette
```

## Data Sources

- **powermetrics** — CPU/GPU power draw, per-process CPU time
- **ioreg** — battery health, capacity, voltage, temperature
- **pmset** — sleep prevention assertions

## License

MIT
