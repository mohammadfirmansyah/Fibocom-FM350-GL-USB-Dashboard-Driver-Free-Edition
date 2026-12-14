# How the app works inside

One executable plays every part: installer, Windows service, tray icon and dashboard window. Only the service talks to the modem. Everything else asks the service.

```mermaid
flowchart TB
    UI["Window, tray or browser<br/>gui · web"] -->|"127.0.0.1 + token"| API["Local API<br/>api"]
    API --> Engine["Engine<br/>engine"]
    API --> AI["Smart AI<br/>ai"]
    AI --> Engine
    Engine -->|"AT commands"| Modem["Modem<br/>modem · at · esim"]
    Modem <-->|"USB serial port"| FM[("FM350-GL")]
    Engine -->|"address, route, DNS"| Win["Windows network<br/>device · netcfg"]
    FM <-->|"RNDIS adapter"| Win
    AI -.->|"cloud mode only,<br/>masked by privacy"| Claude["Claude API"]
```

## The packages

| Package | What it does |
|---|---|
| [`engine`](engine) | The heart of the service: finds the modem, owns its AT port, connects, watches, repairs, counts data and keeps the limits |
| [`modem`](modem) | The AT commands of the FM350-GL and the parsers of its answers; also the APN list of the operators |
| [`at`](at) | One AT channel for everybody: one command at a time, unsolicited messages sorted out |
| [`esim`](esim) | eSIM profiles (GSMA SGP.22) over the same AT port |
| [`device`](device) | Finds the modem among the Windows devices: AT port, network adapter, driver state, routes |
| [`netcfg`](netcfg) | Gives the modem's adapter its address, route and DNS, and checks whether the internet answers through it |
| [`usage`](usage) | Counts data by hour, day, month and session, checks the limits and forecasts |
| [`ai`](ai) | Smart AI: the question tree, the glossary, the AT dictionary and the optional cloud mode |
| [`api`](api) | The local HTTP API with live events, for the window, the tray and the browser |
| [`web`](web) | The interface itself: plain HTML, CSS and JavaScript |
| [`gui`](gui) | The WebView2 window and the tray icon |
| [`setup`](setup) | Setup, update and removal, with the setup screen |
| [`service`](service) | Runs engine, Smart AI and API as a Windows service or in a console |
| [`driverpkg`](driverpkg) | The MediaTek USB serial driver and its installation |
| [`privacy`](privacy) | Masks what leaves the PC: the support report and cloud AI |
| [`config`](config) | The settings, checked and stored; secrets encrypted with Windows DPAPI |
| [`store`](store) | Writes JSON files so that a crash cannot break them |
| [`i18n`](i18n) | English and Indonesian, side by side in the code |
| [`appinfo`](appinfo) | Names, version and folders |
| [`logx`](logx) | The log file with a size limit |
| [`winapi`](winapi) | Small helpers around Windows functions |
| [`iconart`](iconart) | Draws the app icon and the tray icons |

## What runs all the time

The engine keeps six loops going:

| Loop | Its job |
|---|---|
| Device | Notices the modem, opens the port, reads signal, SIM and session, and starts over when it is unplugged |
| Watchdog | Checks the internet every 20 seconds and repairs in steps |
| Traffic | Reads the counters of the network adapter for speed and usage |
| SMS | Keeps the messages in step with the modem |
| Scheduler | Runs the schedules of the user |
| Saving | Writes statistics and usage to disk |

Everything they find out goes into one snapshot. The API hands it out, and the pages draw it.

## Good to know

- **One owner per port.** A serial port has one user at a time. That is why only the service opens it, and why a second copy of the app refuses to start without `--no-modem`.
- **A failed check is not a dead line.** A VPN may refuse or swallow the test packets. `netcfg` then looks whether the answers to Windows' own connections arrive through the modem before anything is repaired.
- **Placeholders are not measurements.** The modem sends values such as SINR 8192 while its radio restarts. `modem` sorts them out, so they reach neither the charts nor the medals.

---

**Bahasa Indonesia.** Satu berkas program memegang semua peran: pemasang, layanan Windows, ikon tray dan jendela dasbor. Hanya layanannya yang berbicara dengan modem; bagian lain bertanya ke layanan lewat API lokal di `127.0.0.1`. Tabel di atas menjelaskan tugas setiap paket. Mesin (`engine`) menjalankan enam putaran tanpa henti: perangkat, watchdog, lalu lintas data, SMS, jadwal dan penyimpanan. Semua temuannya masuk ke satu potret keadaan yang dibaca semua halaman.
