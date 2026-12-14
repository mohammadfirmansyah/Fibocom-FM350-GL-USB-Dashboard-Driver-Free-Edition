<p align="center"><img src="winres/icon256.png" width="112" alt="Dashboard Fibocom FM350 GL icon"></p>

<h1 align="center">Fibocom FM350-GL USB Dashboard<br><sub>Driver-Free Edition</sub></h1>

<p align="center">
  <b>Plug in your FM350-GL and get online, with no driver hunting, no AT commands and no scripts.</b><br>
  <i>Colokkan FM350-GL Anda dan langsung online, tanpa mencari driver, tanpa perintah AT, tanpa skrip.</i>
</p>

<p align="center">
  <a href="https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/releases/latest"><img height="38" alt="Download for Windows" src="https://img.shields.io/badge/Download-for%20Windows-2ea44f?style=for-the-badge"></a>
</p>

<p align="center">
  <a href="https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition?label=Release&color=2ea44f"></a>
  <img alt="Windows 10/11 x64" src="https://img.shields.io/badge/Windows-10%20%7C%2011%20x64-0078D4">
  <a href="https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/actions/workflows/build.yml"><img alt="Build and tests" src="https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/actions/workflows/build.yml/badge.svg?branch=main"></a>
  <a href="LICENSE"><img alt="Apache License 2.0" src="https://img.shields.io/badge/License-Apache--2.0-555555"></a>
  <img alt="Go 1.27" src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white">
  <img alt="English and Bahasa Indonesia" src="https://img.shields.io/badge/UI-English%20%7C%20Bahasa%20Indonesia-8250df">
  <img alt="No telemetry" src="https://img.shields.io/badge/Telemetry-none-555555">
</p>

<p align="center"><b>English</b> · <a href="#bahasa-indonesia">Bahasa Indonesia</a></p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/en/dashboard-dark.webp">
    <img src="docs/screenshots/en/dashboard-light.webp" width="100%" alt="The dashboard: the mission with all eight steps done, the modem online for five hours on 5G NSA, and the Smart AI co-pilot with the settings it chose">
  </picture>
  <br><sub>The app with the data of a real FM350-GL, five hours into a session. (<a href="#about-the-pictures">About the pictures</a>)</sub>
</p>

**Dashboard Fibocom FM350 GL** turns the Fibocom FM350-GL 5G USB modem into a plug-and-play internet device for Windows. One program installs the driver and a background service, keeps you connected, and gives you a game-style dashboard with a Smart AI that explains everything from the modem's live data.

<table align="center">
<tr>
<td align="center"><b>17.5 s</b><br><sub>from the approved Windows<br>prompt to the internet</sub></td>
<td align="center"><b>14 hours</b><br><sub>checked every 20 seconds,<br>not one check failed</sub></td>
<td align="center"><b>32 MB</b><br><sub>of memory for<br>the service</sub></td>
<td align="center"><b>273</b><br><sub>words and AT commands<br>explained</sub></td>
<td align="center"><b>1 file</b><br><sub>with the driver inside,<br>21.9 MB</sub></td>
</tr>
</table>

<p align="center"><sub>Measured, not promised. The details are under <a href="#proof-not-promises">Proof, not promises</a>.</sub></p>

**Contents:** [Why you'll love it](#why-youll-love-it) · [See it in action](#see-it-in-action) · [Proof, not promises](#proof-not-promises) · [One app instead of a pile of tools](#one-app-instead-of-a-pile-of-tools) · [Get started](#get-started-in-three-steps) · [Everything it does](#everything-it-does) · [Requirements](#requirements) · [Privacy and safety](#privacy-and-safety) · [Honest limitations](#honest-limitations) · [Questions and answers](#questions-and-answers) · [Build from source](#build-from-source) · [Licence](#licence) · [Spread the word](#spread-the-word)

## Why you'll love it

- 🔌 **Driver-free setup.** One `.exe` carries the signed MediaTek driver, the service and the dashboard. Click **Install now**, approve once, and you're done. Setup needs no internet.
- ⚡ **Always online.** It connects when Windows starts, before anyone signs in. It watches the internet, heals the connection by itself, and keeps the modem as a backup while Wi-Fi is on.
- 🎮 **A dashboard that plays like a game.** Ten zones on one top bar, and a mission that activates your modem step by step while the Smart AI co-pilot explains every setting it chose for you. Earn XP, levels and 44 medals in a liquid-glass design with light and dark themes, drawn by your fastest graphics card.
- 🧠 **Smart AI that never makes things up.** Every answer comes from the modem's live data through guided questions, and it works offline. Add your own Claude API key to chat freely with Claude, on the newest model your account offers.
- 📖 **Learn every word.** 172 technical and everyday terms, from RSRP, APN and PDP to firewall and QR code, are underlined where they appear. Each one has an essence of its own in one sentence, followed by what it does on the very page you are looking at. A five-question quiz earns XP and medals.
- 🖥️ **An AT terminal that teaches.** 101 commands are explained while you type: what they do, how to read the answer, and whether they only read or also change something.
- 📶 **Full radio control.** 5G/4G modes, band lock, operator selection, carrier aggregation, the speed ceiling your network grants, and a built-in speed test.
- 💳 **SIM and eSIM in one place.** Download and switch eSIM profiles, manage PIN and PUK, see your phone number, read SMS and use operator services.
- 📊 **Never blow your quota.** Monthly and daily limits with warnings, automatic disconnect, and a forecast that names the day your data would run out.
- 🩺 **One-click diagnostics.** A check-up of modem, SIM, network and Windows, and everything the modem can tell, with its own replies.
- 🔒 **Private by design.** It runs only on your PC, without telemetry or an account. The IMEI, ICCID, EID and phone numbers are masked.
- 🌐 **English and Bahasa Indonesia**, switchable at any time.

## See it in action

### Smart AI explains your own numbers

Pick a question, and the answer uses the values of *your* modem. Every answer opens the next questions, more than 400 topics in all. It works offline and needs no account.

<p align="center"><img src="docs/screenshots/en/smart-ai.webp" width="100%" alt="Smart AI answers the question what the signal numbers mean with the modem's own RSRP, SINR and RSRQ values; next to it the explorer map with twelve branches"></p>

### Every word explained, right where it stands

Point at an underlined word. First comes its essence, then its job on this very page. The quiz makes it stick.

<table>
<tr>
<td width="58%"><img src="docs/screenshots/en/glossary.webp" alt="A pop-up explains SINR: how far your signal rises above noise and interference, and what it means on the Signal page"></td>
<td width="42%"><img src="docs/screenshots/en/quiz.webp" alt="The word quiz: a correct answer, followed by what the word means on this page"></td>
</tr>
</table>

### A terminal that teaches

Type a command and read what it does *before* you send it. The dictionary beside it explains all 101 commands. Commands that could cut the connection, lock the SIM or cost credit ask first.

<p align="center"><img src="docs/screenshots/en/at-terminal.webp" width="100%" alt="The AT terminal with the modem's replies and an explanation of AT+GTCCINFO, next to the AT dictionary"></p>

### One click checks everything

<p align="center"><img src="docs/screenshots/en/check-up.webp" width="100%" alt="The full check-up: sixteen results from USB and driver to SIM, signal, Windows route, DNS and internet, all normal, with quick fixes below"></p>

### Light or dark, wide or narrow

The window adapts from full screen down to a strip beside your work. The top bar always stays one row; zones that do not fit move into a menu.

<table>
<tr>
<td width="75%"><img src="docs/screenshots/en/dashboard-dark.webp" alt="The dashboard in the dark theme"></td>
<td width="25%"><img src="docs/screenshots/en/narrow.webp" alt="The same dashboard in a narrow window: the zones shrink to icons and the cards stack"></td>
</tr>
</table>

### The other zones

<table>
<tr>
<td width="50%"><img src="docs/screenshots/en/signal.webp" alt="Signal page with live charts of the signal score, RSRP, SINR and RSRQ"><br><b>Signal:</b> live charts, and history for up to 60 days.</td>
<td width="50%"><img src="docs/screenshots/en/radio.webp" alt="Choice of the 5G option, the network mode and the band lock"><br><b>Radio control:</b> 5G option, network mode and band lock.</td>
</tr>
<tr>
<td><img src="docs/screenshots/en/data.webp" alt="Data page with usage by the hour, plan, daily limit and forecast"><br><b>Data:</b> usage, plan, daily limit and forecast.</td>
<td><img src="docs/screenshots/en/esim.webp" alt="eSIM profiles with buttons to enable, rename and delete, and a form to add one"><br><b>SIM and eSIM:</b> switch, rename, add and delete profiles.</td>
</tr>
<tr>
<td><img src="docs/screenshots/en/sms.webp" alt="SMS conversation with delivery reports in the dark theme"><br><b>SMS:</b> conversations with delivery reports.</td>
<td><img src="docs/screenshots/en/achievements.webp" alt="Achievements page with level 6 and the unlocked medals"><br><b>Achievements:</b> levels and medals for real milestones.</td>
</tr>
<tr>
<td><img src="docs/screenshots/en/modem-data.webp" alt="List of everything the modem reports, each fact with its AT command"><br><b>All modem data:</b> 57 facts, each with its command and the modem's own reply.</td>
<td><img src="docs/screenshots/en/settings.webp" alt="Smart AI settings with the Claude key, model and reasoning effort"><br><b>Settings:</b> with notes on why each one matters.</td>
</tr>
</table>

## Proof, not promises

### On a real modem

One FM350-GL-00 (firmware 81600.0000.00.29.24.02_F30) on USB, a PC with Windows 11, and a Smartfren SIM in Indonesia. For most of the day the signal was only fair: an average RSRP of −98 dBm and a score of 52 out of 100, on 5G NSA with LTE B3 + B1. Everything below was read from the app's own log and history of 14 December 2026.

| You may ask | What happened |
|---|---|
| How long until the first connection? | **17.5 seconds** after the Windows prompt was approved: 2 for setup, the rest for connecting. The app and its data had been removed completely before; Windows still knew the driver. |
| And after a restart of the PC? | Online **40 seconds** after Windows began to boot, without a click. The app needed 22 of them. |
| Does it really repair itself? | At 02:09 the modem's address vanished from Windows in the middle of a session. The watchdog noticed, reactivated the data session, and the internet was back **35 seconds** after the first failed check. |
| What if the modem moves to another USB port? | Windows treats it as a new device there. The app installed the driver for it and was online again after **28 seconds**. |
| Does it stay online? | Checked every 20 seconds from 05:50 to 20:20: **14 hours without one failed check**. |
| Do updates interrupt me? | The app was updated three times that day. Each time the service was back after **3 to 4 seconds** and took over the running connection. |
| Does it get along with a VPN? | Cloudflare WARP ran on top of the modem for more than an hour and was switched off and on in between: **no false alarm**, no interrupted session. |
| How fast is it? | **78.1 Mbps** down and **19.2 Mbps** up in the built-in speed test. In the evening, with a better signal (score 72), a download reached **172 Mbps** in its best second. Median latency: 27 ms. |
| What does it cost my PC? | **32 MB** of memory and **0.4 %** of one processor core (Core i7-11700K), averaged over 4.6 hours. |
| Does it slow the modem down? | Reading all 57 facts takes 50 questions and **0.16 seconds**. |

<p align="center"><img src="docs/screenshots/en/stats.webp" width="100%" alt="Stats page with 24 hours of speed, latency and failed internet checks, the speed test result and the automatic recovery"></p>

<p align="center"><sub>That day on the Stats page. The two spikes under <i>Failed internet checks</i> are the incident at 02:09 and the minutes in which the modem moved between USB ports.</sub></p>

### In the workshop

| Check | Result |
|---|---|
| Automated tests | **122 tests**, all passed. `build.cmd` runs them before every build, and [GitHub repeats them](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/actions/workflows/build.yml) on a clean Windows PC for every change. |
| The same file for everybody | The build is reproducible: the same commit gives the same SHA-256 on another PC. So you can check that the download comes from this code. |
| Click test | A robot opens every page in Microsoft Edge and presses the buttons in English and in Indonesian: **1,218 presses, no error** in the console, and nothing wider than the window at six window sizes. Repeat it with [`tools/uitest`](tools/uitest/main.go). |
| Setup screen | **41 of 41** checks passed, including a cancelled Windows prompt. |
| Words and commands | **172 words and 101 AT commands.** A test fails as soon as the app uses an abbreviation or sends a command the glossary does not explain. |
| Driver | MediaTek's own files, unchanged. Windows confirms their signature as *valid*, by *Microsoft Windows Hardware Compatibility Publisher*. |
| Network | One open port, `127.0.0.1:47350`, reachable only from this PC. |

### What is not proven yet

- **One modem, one operator, one PC.** Other firmware versions, other operators and Windows 10 have not been tested by us yet. [Tell us how it works for you.](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/issues)
- **5G standalone (SA)** could not be tried; the network used here is 5G NSA.
- **eSIM:** reading an eSIM card and its profiles worked with a real card. Downloading and switching profiles are built, but have not been tried with a real activation code.
- **Cloud mode:** tested against a simulated Claude server, not yet with a real API key.
- **VPNs other than Cloudflare WARP:** some silently swallow the app's test packets, which looks like a dead line. One of them made an earlier build repair a connection that was fine. The app now checks a second way. That passes our simulated cases, but we have not repeated it with such a VPN yet.

### About the pictures

Every picture shows the real app with the recorded data of the modem described above. Phone, card and serial numbers, IP addresses and cell numbers are replaced by invented ones. The SMS messages, the eSIM profiles, the 100 GB plan and the PC that is being set up for the first time are examples.

## One app instead of a pile of tools

| Task | The usual way | With this app |
|---|---|---|
| Driver | Search for the MediaTek serial driver and install it by hand | Built in and installed for you |
| Connecting | Run AT commands or scripts as administrator, every time | Automatic at startup, and it heals itself |
| Signal and bands | Read `AT+GTCCINFO` and type `AT+GTACT` by hand | Live charts, and band lock with a few clicks |
| eSIM profiles | A separate LPA tool | Built in |
| SMS and USSD | `AT+CMGL` and `AT+CUSD` in a terminal | Conversations and USSD sessions |
| Data limits | A separate counter app | Daily and monthly limits with auto-disconnect |
| Troubleshooting | Guesswork and forum threads | A check-up plus the Smart AI |

## Get started in three steps

1. **Download** the `.exe` file from the [latest release](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/releases/latest), or [build it yourself](#build-from-source).
2. **Run it.** The setup page checks Windows, the modem and the driver. Click **Install now** and approve the Windows (UAC) prompt once.
3. **You're online.** The service connects the modem by itself, now and after every restart, and a tray icon shows the connection state.

<p align="center"><img src="docs/screenshots/en/installer.webp" width="100%" alt="The setup screen on a new PC: the modem is detected, the missing driver will be installed, one button starts the installation"></p>

- **Update:** run the newer `.exe` and choose **Update now**. Settings and history are kept.
- **Uninstall:** Windows Settings → Apps → *Dashboard Fibocom FM350 GL* → Uninstall, or run the exe with `--uninstall` (add `--purge` to also delete the app data). The modem is disconnected cleanly, and the driver stays installed.

The program is installed to `C:\Program Files\Dashboard Fibocom FM350 GL\` and keeps its data in `C:\ProgramData\Dashboard Fibocom FM350 GL\`.

## Everything it does

**Connection**
- A Windows service that connects when Windows starts, before anyone signs in, and whenever the modem is plugged in.
- A watchdog that checks the internet every 20 seconds (adjustable) and repairs in steps: reactivate the data session, register again, restart the radio and, if you allow it, reset the USB device.
- Works next to Wi-Fi or Ethernet. You choose which one goes first; the modem stays connected as a backup.
- Works with a VPN on top. One that refuses or swallows the test packets is not mistaken for an outage: the app then checks whether the answers to Windows' own connections arrive through the modem.
- The APN comes from the SIM (36 operators in 11 countries are known), or enter your own, remembered per SIM. IPv4, IPv6 or both, the operator's DNS or your own, MTU, and a switch for data roaming.
- Connect, disconnect, reconnect, airplane mode, radio restart, modem reboot and USB reset.
- Installs the signed driver by itself, also when the modem moves to another USB port.

**Signal and network**
- Live RSRP, RSRQ, SINR and a score from 0 to 100, serving and neighbour cells, carrier aggregation, cell changes and modem temperature, from the last ten minutes to the last 60 days.
- Network mode (5G/4G/3G combinations), 5G SA/NSA option, lock for every band the modem offers, operator scan and manual operator selection.
- Network QoS: the QCI class and the maximum bitrate the network grants your SIM.
- A speed test with history, on Cloudflare or your own server.

**Data usage**
- Counters by the hour, day and month, and a list of sessions with the reason each one ended.
- A data plan by month, week, day or validity period, plus a daily limit. Warnings at the percentages you choose, then notify or disconnect.
- A forecast that names the day your data would run out.
- Match the counter with your operator's figure, and choose whether uploads count.

**SIM and eSIM**
- Physical slots are always shown as a card (an eSIM card too); a downloaded digital profile is shown as eSIM.
- PIN and PUK entry, PIN lock on/off and PIN change, with the remaining attempts. The PIN can be stored encrypted and entered for you.
- The SIM's phone number: read from the SIM, learned from the operator's reply or typed by you, and masked on screen.
- eSIM profiles: list, enable, disable, rename and delete, download with an activation code, SM-DS discovery and notifications.
- A read-only phonebook.

**SMS and USSD**
- Conversations, long messages, delivery reports, delete and the SMS centre. An archive on your PC keeps every message, and can empty the SIM memory for you.
- Balance and quota over your operator's SMS service, where it offers one (built in for Smartfren).
- USSD sessions (these need IMS registration, see [Honest limitations](#honest-limitations)).

**Diagnostics**
- A one-click check-up and quick fixes.
- *Everything the modem reports*: 57 facts with their AT commands and raw replies.
- The last network failure reason, the service log, and a support report you can attach to an issue: identifiers and IP addresses are masked, messages are left out.
- An AT terminal beside a dictionary of 101 AT commands. It completes what you type, explains it while you type, shows whether a command only reads or changes something, and asks first when one could cut the connection, lock the SIM or cost credit.

**Smart AI**
- A local expert system. Every answer comes from a tree of template questions built on the modem's live data, so it works offline and never makes things up.
- A question game: you pick questions as buttons, every answer opens the next ones, and the explorer map counts the topics you have discovered.
- Actions that change something always ask for confirmation first.
- An optional cloud mode with Claude, using your own Anthropic API key (Settings): type any question in the chat, or ask for a deeper answer to a template question.
- The model list comes live from the Claude API for your key: new models and new settings (such as effort levels) appear by themselves, retired models disappear, and an *always the newest* choice follows each model line. A model the list does not show yet can be entered by its ID. Every request uses exactly what its model supports, and a retired or unavailable model is replaced automatically with a notice.
- A glossary of 172 terms in five chapters: signal and radio, network and internet, SIM and identity, modem with Windows and AI, and the game itself. A dictionary of 101 AT commands adds five more: every command the app sends, the modem answers or the terminal accepts. Every page ends with its own word list, which quotes the page and leads you to the spot. Lessons are always answered on the PC, so they cost nothing in cloud mode either.

**Automation and desktop**
- Up to 24 schedules with ten actions, such as reconnect, airplane mode, radio restart, modem reboot, a speed test or a balance check.
- Windows notifications you can switch one by one: connection, SMS, data, weak signal, recovery and temperature.
- A tray icon with the connection state and a quick menu.
- Levels, ranks and 44 medals, some of them secret, and a history of your milestones.
- Light and dark themes, and an English/Indonesian switch (English by default).
- The window draws on the fastest graphics card by default, for this app only. Change it under Settings → Language & theme → Graphics.

## Requirements

- Windows 10 version 1809 or newer, or Windows 11, 64-bit (x64).
- A Fibocom FM350-GL in USB mode, for example in an M.2-to-USB adapter.
- Microsoft Edge WebView2 Runtime, which comes with Windows 11 and current Windows 10. Without it, the dashboard opens in your browser.

## Privacy and safety

- **Everything runs on your PC.** There is no telemetry and no account. The service API listens on `127.0.0.1` only and needs a per-installation token.
- **What goes out to the internet:** the connection check opens and closes a connection to public servers such as `1.1.1.1` without sending anything. A speed test talks to Cloudflare or your own server, eSIM functions to your operator's eSIM servers, and cloud AI to Anthropic, each only when you use it.
- **Masked:** the IMEI, IMSI, ICCID, EID and phone numbers in the dashboard, the support report and AI answers.
- **Cloud AI is off by default.** When you turn it on, Anthropic receives your question, a short status and the results the app looks up, masked as well, without IP addresses and without the number of your cell, which would reveal where you are.
- **Encrypted:** a stored SIM PIN and API key, with Windows DPAPI.
- **The IMEI cannot be changed.** The AT terminal blocks IMEI writes, also when they hide behind another command on the same line.
- **Nothing hidden:** the executable is not packed, compressed or obfuscated.

## Honest limitations

- **GNSS/GPS:** the FM350-GL firmware answers `AT+GTGPS?` with an error, so there is no location feature.
- **USSD** needs IMS registration. When the network does not register IMS (`AT+CIREG?` reports *not registered*), USSD codes fail; use the operator services over SMS instead.
- **Phone number:** many SIMs do not store their own number (`AT+CNUM` is empty). The app then learns it from the operator's reply or lets you type it.
- **eSIM card or built-in chip:** the modem cannot tell a removable eSIM card from a soldered eUICC, so you can mark the slot yourself.
- **Smart AI** runs locally as a rule-based expert system, not a language model: it answers its question buttons. Typed questions need the cloud mode (Claude) with your own API key; Anthropic bills that usage to the key's account.
- **Antivirus:** a new, unsigned build can trigger a heuristic false positive. Signing the build (see below) is the real fix. You can also report a false positive to [Microsoft](https://www.microsoft.com/en-us/wdsi/filesubmission) or [Avira](https://www.avira.com/en/analysis/submit).

## Questions and answers

**Windows says it protected my PC. What now?**
The release is not signed yet, and Windows warns about programs few people have run. Compare the file with the SHA-256 published next to it (in PowerShell: `Get-FileHash .\Dashboard*.exe`). If both match, choose *More info* → *Run anyway*. You can also [build the program yourself](#build-from-source): the same commit gives the same file.

**What does it cost?**
Nothing. Only the optional cloud AI uses your own Anthropic key, and Anthropic bills that usage.

**Do I need to know AT commands?**
No. The app sends them for you. If you are curious, the terminal teaches you all 101.

**Can I use Wi-Fi at the same time?**
Yes. Decide in the settings which one Windows uses first. The other one takes over when it drops.

**Does it work with other modems, or with an FM350-GL inside a laptop?**
It is made for the FM350-GL on USB. Many laptops connect the same card over PCIe, which this app does not support.

**Can it unlock the modem or change the IMEI?**
No. Changing the IMEI is refused.

## Build from source

You need Go 1.27.4 or newer. `tools\setup-dev.ps1` installs a portable Go into `%LOCALAPPDATA%\Programs\Go` and downloads the modules.

```bat
powershell -ExecutionPolicy Bypass -File tools\setup-dev.ps1
build.cmd
```

`build.cmd` runs `go vet` and the tests, then writes `dist\Dashboard Fibocom FM350 GL.exe` and its SHA-256. In a clean checkout the same commit and Go version always give the same file. It installs [go-winres](https://github.com/tc-hib/go-winres) on first use, which embeds the icon, manifest and version information.

- `build.cmd -SkipTests` builds without the tests.
- `build.cmd -Version 2026.12.8` sets the version.
- **Code signing:** set `FM350_SIGN_PFX` (and `FM350_SIGN_PASSWORD`), or set `FM350_SIGN_THUMBPRINT`. `FM350_SIGN_TIMESTAMP` overrides the timestamp server.
- **Icons:** `go run ./tools/genicon` renders `winres\icon*.png`.
- **UI preview without a modem:** `"dist\Dashboard Fibocom FM350 GL.exe" --console --no-modem --data <folder>`. It runs next to the installed app. Without `--no-modem`, the app refuses to start a second time while its service is running, because only one program can use the modem port.
- **Click test:** `cd tools\uitest`, then `go run . -exe "..\..\dist\Dashboard Fibocom FM350 GL.exe" -out report`. It runs without modem access, takes about an hour and leaves the installed app alone.

## Project layout

| Path | Contents |
|---|---|
| `main.go` | Entry point: setup, service, window, tray and command-line modes |
| `internal/engine` | Connection logic, watchdog, usage, SMS, SIM/eSIM, scheduler and achievements |
| `internal/modem`, `internal/at` | FM350-GL AT commands, parsers and the serial port |
| `internal/esim` | eSIM (eUICC) profile management over the AT channel |
| `internal/ai` | Smart AI: the template question tree, glossary, AT dictionary, insights and the optional cloud mode |
| `internal/api`, `internal/web` | Local HTTP API, live events and the embedded dashboard (HTML/CSS/JS) |
| `internal/privacy` | Masks what leaves the PC: the support report and cloud AI |
| `internal/setup`, `internal/service` | Installer, update/uninstall and the Windows service |
| `internal/driverpkg` | The embedded, signed MediaTek USB serial driver |
| `internal/gui`, `internal/winapi` | WebView2 window, tray icon and Windows API helpers |
| `internal/config`, `internal/usage`, `internal/store`, `internal/i18n`, … | Settings, counters, storage and English/Indonesian text |
| `tools/` | `build.ps1`, `setup-dev.ps1`, `genicon` and the click test `uitest` |
| `docs/` | The pictures of this page, and `social-preview.png`, the card for shared links |
| `winres/` | Icon PNGs and the manifest and version information |
| `.github/` | The build on GitHub, and the forms for issues and pull requests |
| `LICENSE`, `NOTICE`, `THIRD-PARTY-NOTICES.txt` | The licence of the code, its distributor, and the licences of the libraries inside |

How the code is organised and how you can help is described in [CONTRIBUTING.md](CONTRIBUTING.md) and [internal/README.md](internal/README.md). Every version is listed in the [changelog](CHANGELOG.md).

## Licence

The code is published under the [Apache License 2.0](LICENSE). You may use, change and share it, also commercially. Keep the [NOTICE](NOTICE) with the name of the distributor and the link to this repository when you pass it on. The MediaTek driver and the libraries keep their own terms.

## Credits

- Inspired by the community PowerShell scripts *Fibocom FM350 Connect for Windows*. This app is a complete rewrite in Go.
- The `usb2ser_tm` USB serial driver is © MediaTek Inc. and is redistributed unmodified, with its signed catalog.
- Built with [go.bug.st/serial](https://github.com/bugst/go-serial), [go-webview2](https://github.com/jchv/go-webview2), [euicc-go](https://github.com/damonto/euicc-go), [anthropic-sdk-go](https://github.com/anthropics/anthropic-sdk-go) and [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys). The licences of every library inside the program are in [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).
- Fibocom and MediaTek are trademarks of their owners. This project is not affiliated with them.
- Distributed by **mohammadfirmansyah** — © 2026. The app shows this line, with the link to this repository, at the bottom of every screen and of the installer.

## Spread the word

Does this app keep your FM350-GL online? Help other FM350-GL owners find it:

- ⭐ **Star this repository** so more people see it.
- 📣 **Share the link** in your modem, 5G and operator communities.
- 🧪 **[Tell us your results](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/issues/new?template=compatibility_report.yml):** operator, firmware and speed. They turn "not proven yet" into proof.
- 🐞 **[Report problems](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/issues/new?template=bug_report.yml)** with the support report from the Diagnostics page attached. It is masked and contains no messages.
- 🔐 **Found a security hole?** Please report it [privately](SECURITY.md).

---

## Bahasa Indonesia

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/id/dashboard-dark.webp">
    <img src="docs/screenshots/id/dashboard-light.webp" width="100%" alt="Dasbor: misi dengan delapan langkah yang sudah selesai, modem online lima jam di 5G NSA, dan kopilot Smart AI dengan setelan yang dipilihnya">
  </picture>
  <br><sub>Aplikasi dengan data FM350-GL sungguhan, lima jam setelah tersambung. (<a href="#tentang-gambar-gambar-ini">Tentang gambar-gambar ini</a>)</sub>
</p>

**Dashboard Fibocom FM350 GL** mengubah modem USB 5G Fibocom FM350-GL menjadi perangkat internet colok-langsung-jalan untuk Windows. Satu program memasang driver dan layanan latar, menjaga Anda tetap tersambung, dan menampilkan dasbor bergaya game dengan Smart AI yang menjelaskan semuanya dari data modem secara langsung.

<p align="center">
  <a href="https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/releases/latest"><img height="38" alt="Unduh untuk Windows" src="https://img.shields.io/badge/Unduh-untuk%20Windows-2ea44f?style=for-the-badge"></a>
</p>

<table align="center">
<tr>
<td align="center"><b>17,5 detik</b><br><sub>dari persetujuan Windows<br>sampai online</sub></td>
<td align="center"><b>14 jam</b><br><sub>diperiksa tiap 20 detik,<br>tak satu pun gagal</sub></td>
<td align="center"><b>32 MB</b><br><sub>memori untuk<br>layanannya</sub></td>
<td align="center"><b>273</b><br><sub>istilah dan perintah AT<br>dijelaskan</sub></td>
<td align="center"><b>1 berkas</b><br><sub>sudah berisi driver,<br>21,9 MB</sub></td>
</tr>
</table>

<p align="center"><sub>Diukur, bukan dijanjikan. Rinciannya ada di <a href="#bukti-bukan-janji">Bukti, bukan janji</a>.</sub></p>

**Isi:** [Kenapa Anda akan menyukainya](#kenapa-anda-akan-menyukainya) · [Lihat langsung](#lihat-langsung) · [Bukti, bukan janji](#bukti-bukan-janji) · [Satu aplikasi menggantikan banyak alat](#satu-aplikasi-menggantikan-banyak-alat) · [Mulai dalam tiga langkah](#mulai-dalam-tiga-langkah) · [Semua kemampuannya](#semua-kemampuannya) · [Kebutuhan sistem](#kebutuhan-sistem) · [Privasi dan keamanan](#privasi-dan-keamanan) · [Keterbatasan yang jujur](#keterbatasan-yang-jujur) · [Tanya jawab](#tanya-jawab) · [Build dari kode sumber](#build-dari-kode-sumber) · [Lisensi](#lisensi) · [Bantu sebarkan](#bantu-sebarkan)

### Kenapa Anda akan menyukainya

- 🔌 **Instalasi tanpa repot driver.** Satu berkas `.exe` sudah berisi driver MediaTek bertanda tangan, layanan dan dasbor. Klik **Pasang sekarang**, setujui sekali, selesai. Pemasangan tidak memerlukan internet.
- ⚡ **Selalu online.** Tersambung saat Windows menyala, bahkan sebelum ada yang login. Aplikasi memantau internet, memulihkan koneksi sendiri, dan menjadikan modem cadangan saat Wi-Fi aktif.
- 🎮 **Dasbor yang dimainkan seperti game.** Sepuluh zona dalam satu baris atas, dan misi yang mengaktifkan modem langkah demi langkah sementara kopilot Smart AI menjelaskan setiap setelan yang dipilihnya untuk Anda. Kumpulkan XP, level dan 44 medali dalam desain liquid glass dengan tema terang dan gelap, digambar oleh kartu grafis tercepat Anda.
- 🧠 **Smart AI yang tidak pernah mengarang.** Setiap jawaban berasal dari data modem secara langsung lewat pertanyaan terpandu, dan tetap berjalan offline. Tambahkan API key Claude milik Anda untuk mengobrol bebas dengan Claude, dengan model terbaru yang tersedia di akun Anda.
- 📖 **Pelajari setiap istilah.** 172 istilah teknis dan populer, dari RSRP, APN dan PDP hingga firewall dan kode QR, digarisbawahi di tempat munculnya. Masing-masing punya inti sendiri dalam satu kalimat, disusul perannya di halaman yang sedang Anda lihat. Kuis lima soal memberi XP dan medali.
- 🖥️ **Terminal AT yang mengajari.** 101 perintah dijelaskan sambil Anda mengetik: fungsinya, cara membaca jawabannya, dan apakah perintah itu hanya membaca atau juga mengubah sesuatu.
- 📶 **Kendali radio penuh.** Mode 5G/4G, kunci band, pemilihan operator, carrier aggregation, batas kecepatan yang diberikan jaringan, dan uji kecepatan bawaan.
- 💳 **SIM dan eSIM dalam satu tempat.** Unduh dan ganti profil eSIM, kelola PIN dan PUK, lihat nomor HP Anda, baca SMS dan pakai layanan operator.
- 📊 **Kuota tidak jebol.** Batas bulanan dan harian dengan peringatan, pemutusan otomatis, dan prakiraan yang menyebut tanggal kuota Anda akan habis.
- 🩺 **Diagnostik sekali klik.** Pemeriksaan modem, SIM, jaringan dan Windows, ditambah semua yang bisa diceritakan modem, lengkap dengan balasan aslinya.
- 🔒 **Privasi sejak awal.** Hanya berjalan di PC Anda, tanpa telemetri dan tanpa akun. IMEI, ICCID, EID dan nomor telepon disamarkan.
- 🌐 **Bahasa Inggris dan Bahasa Indonesia**, bisa diganti kapan saja.

### Lihat langsung

#### Smart AI menjelaskan angka Anda sendiri

Pilih pertanyaan, dan jawabannya memakai nilai dari modem *Anda*. Setiap jawaban membuka pertanyaan berikutnya, lebih dari 400 topik seluruhnya. Semuanya berjalan offline dan tanpa akun.

<p align="center"><img src="docs/screenshots/id/smart-ai.webp" width="100%" alt="Smart AI menjawab apa arti angka sinyal dengan RSRP, SINR dan RSRQ dari modem itu sendiri; di sampingnya peta penjelajah dengan dua belas cabang"></p>

#### Setiap istilah dijelaskan di tempatnya

Arahkan kursor ke kata bergaris bawah. Intinya muncul lebih dulu, lalu perannya di halaman itu. Kuisnya membuat Anda ingat.

<table>
<tr>
<td width="58%"><img src="docs/screenshots/id/glossary.webp" alt="Pop-up yang menjelaskan SINR: seberapa jauh sinyal mengungguli derau dan gangguan, serta artinya di halaman Sinyal"></td>
<td width="42%"><img src="docs/screenshots/id/quiz.webp" alt="Kuis kata: jawaban yang benar, disusul arti kata itu di halaman ini"></td>
</tr>
</table>

#### Terminal yang mengajari

Ketik perintah dan baca fungsinya *sebelum* Anda mengirimnya. Kamus di sampingnya menjelaskan semua 101 perintah. Perintah yang bisa memutus koneksi, mengunci SIM atau memakan pulsa meminta izin lebih dulu.

<p align="center"><img src="docs/screenshots/id/at-terminal.webp" width="100%" alt="Terminal AT dengan balasan modem dan penjelasan AT+GTCCINFO, di samping kamus perintah AT"></p>

#### Satu klik memeriksa semuanya

<p align="center"><img src="docs/screenshots/id/check-up.webp" width="100%" alt="Pemeriksaan menyeluruh: enam belas hasil dari USB dan driver sampai SIM, sinyal, rute Windows, DNS dan internet, semuanya normal, dengan perbaikan cepat di bawahnya"></p>

#### Terang atau gelap, lebar atau sempit

Jendelanya menyesuaikan diri dari layar penuh sampai lajur sempit di samping pekerjaan Anda. Bilah atas selalu satu baris; zona yang tidak muat pindah ke dalam menu.

<table>
<tr>
<td width="75%"><img src="docs/screenshots/id/dashboard-dark.webp" alt="Dasbor dalam tema gelap"></td>
<td width="25%"><img src="docs/screenshots/id/narrow.webp" alt="Dasbor yang sama di jendela sempit: zona menjadi ikon dan kartunya bertumpuk"></td>
</tr>
</table>

#### Zona lainnya

<table>
<tr>
<td width="50%"><img src="docs/screenshots/id/signal.webp" alt="Halaman Sinyal dengan grafik langsung skor sinyal, RSRP, SINR dan RSRQ"><br><b>Sinyal:</b> grafik langsung, dan riwayat hingga 60 hari.</td>
<td width="50%"><img src="docs/screenshots/id/radio.webp" alt="Pilihan opsi 5G, mode jaringan dan kunci band"><br><b>Kendali radio:</b> opsi 5G, mode jaringan dan kunci band.</td>
</tr>
<tr>
<td><img src="docs/screenshots/id/data.webp" alt="Halaman Kuota dengan pemakaian per jam, paket, batas harian dan prakiraan"><br><b>Kuota:</b> pemakaian, paket, batas harian dan prakiraan.</td>
<td><img src="docs/screenshots/id/esim.webp" alt="Profil eSIM dengan tombol aktifkan, ganti nama dan hapus, serta formulir untuk menambah"><br><b>SIM dan eSIM:</b> ganti, beri nama, tambah dan hapus profil.</td>
</tr>
<tr>
<td><img src="docs/screenshots/id/sms.webp" alt="Percakapan SMS dengan laporan terkirim dalam tema gelap"><br><b>SMS:</b> percakapan dengan laporan terkirim.</td>
<td><img src="docs/screenshots/id/achievements.webp" alt="Halaman Pencapaian dengan level 6 dan medali yang terbuka"><br><b>Pencapaian:</b> level dan medali untuk tonggak yang nyata.</td>
</tr>
<tr>
<td><img src="docs/screenshots/id/modem-data.webp" alt="Daftar semua data modem, masing-masing dengan perintah AT-nya"><br><b>Semua data modem:</b> 57 data, masing-masing dengan perintah dan balasan asli modem.</td>
<td><img src="docs/screenshots/id/settings.webp" alt="Pengaturan Smart AI dengan kunci Claude, model dan tingkat penalaran"><br><b>Pengaturan:</b> dengan catatan mengapa masing-masing penting.</td>
</tr>
</table>

### Bukti, bukan janji

#### Di modem sungguhan

Satu FM350-GL-00 (firmware 81600.0000.00.29.24.02_F30) lewat USB, sebuah PC dengan Windows 11, dan kartu SIM Smartfren di Indonesia. Hampir sepanjang hari sinyalnya hanya tergolong cukup: RSRP rata-rata −98 dBm dan skor 52 dari 100, di 5G NSA dengan LTE B3 + B1. Semua angka di bawah dibaca dari log dan riwayat aplikasi sendiri pada 14 Desember 2026.

| Mungkin Anda bertanya | Yang terjadi |
|---|---|
| Berapa lama sampai sambungan pertama? | **17,5 detik** setelah permintaan Windows disetujui: 2 detik untuk pemasangan, sisanya untuk menyambung. Aplikasi dan datanya sudah dihapus total sebelumnya; hanya drivernya yang masih dikenal Windows. |
| Kalau PC dinyalakan ulang? | Online **40 detik** setelah Windows mulai menyala, tanpa satu klik pun. Aplikasi memakai 22 detik di antaranya. |
| Benarkah pulih sendiri? | Pukul 02.09 alamat modem hilang dari Windows di tengah sesi. Watchdog menyadarinya, mengaktifkan ulang sesi data, dan internet kembali **35 detik** setelah pemeriksaan pertama yang gagal. |
| Kalau modem dipindah ke port USB lain? | Di sana Windows menganggapnya perangkat baru. Aplikasi memasang driver untuknya dan kembali online setelah **28 detik**. |
| Apakah tetap online? | Diperiksa tiap 20 detik dari 05.50 sampai 20.20: **14 jam tanpa satu pun pemeriksaan gagal**. |
| Apakah pembaruan mengganggu? | Hari itu aplikasi diperbarui tiga kali. Setiap kali layanan kembali setelah **3 sampai 4 detik** dan meneruskan koneksi yang sedang berjalan. |
| Akur dengan VPN? | Cloudflare WARP berjalan di atas modem lebih dari satu jam dan sempat dimatikan lalu dinyalakan lagi: **tanpa alarm palsu**, tanpa sesi terputus. |
| Seberapa cepat? | **78,1 Mbps** unduh dan **19,2 Mbps** unggah di uji kecepatan bawaan. Malam harinya, saat sinyal lebih baik (skor 72), sebuah unduhan mencapai **172 Mbps** pada detik terbaiknya. Latensi median: 27 ms. |
| Seberapa berat bagi PC? | Memori **32 MB** dan **0,4 %** dari satu inti prosesor (Core i7-11700K), rata-rata selama 4,6 jam. |
| Apakah membebani modem? | Membaca semua 57 data memerlukan 50 pertanyaan dan **0,16 detik**. |

<p align="center"><img src="docs/screenshots/id/stats.webp" width="100%" alt="Halaman Statistik dengan kecepatan, latensi dan pemeriksaan internet yang gagal selama 24 jam, hasil uji kecepatan dan pemulihan otomatis"></p>

<p align="center"><sub>Hari itu di halaman Statistik. Dua lonjakan pada <i>Pemeriksaan internet gagal</i> adalah kejadian pukul 02.09 dan menit-menit ketika modem dipindah antarport USB.</sub></p>

#### Di bengkel

| Pemeriksaan | Hasil |
|---|---|
| Uji otomatis | **122 uji**, semuanya lolos. `build.cmd` menjalankannya sebelum setiap build, dan [GitHub mengulanginya](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/actions/workflows/build.yml) di PC Windows yang bersih untuk setiap perubahan. |
| Berkas yang sama untuk semua | Build-nya bisa diulang: commit yang sama menghasilkan SHA-256 yang sama di PC lain. Jadi Anda bisa memeriksa bahwa unduhannya berasal dari kode ini. |
| Uji klik | Robot membuka setiap halaman di Microsoft Edge dan menekan tombol-tombolnya dalam bahasa Inggris dan Indonesia: **1.218 kali tekan, tanpa galat** di konsol, dan tidak ada yang lebih lebar dari jendela pada enam ukuran jendela. Ulangi sendiri dengan [`tools/uitest`](tools/uitest/main.go). |
| Layar pemasangan | **41 dari 41** pemeriksaan lolos, termasuk permintaan Windows yang dibatalkan. |
| Istilah dan perintah | **172 istilah dan 101 perintah AT.** Sebuah uji gagal begitu aplikasi memakai singkatan atau mengirim perintah yang belum dijelaskan glosarium. |
| Driver | Berkas asli MediaTek, tanpa perubahan. Windows menyatakan tanda tangannya *valid*, dari *Microsoft Windows Hardware Compatibility Publisher*. |
| Jaringan | Satu port terbuka, `127.0.0.1:47350`, hanya bisa dijangkau dari PC ini. |

#### Yang belum terbukti

- **Satu modem, satu operator, satu PC.** Versi firmware lain, operator lain dan Windows 10 belum kami uji. [Ceritakan hasilnya di tempat Anda.](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/issues)
- **5G standalone (SA)** belum bisa dicoba; jaringan yang dipakai di sini adalah 5G NSA.
- **eSIM:** membaca kartu eSIM dan profilnya berhasil dengan kartu sungguhan. Mengunduh dan mengganti profil sudah dibuat, tetapi belum dicoba dengan kode aktivasi asli.
- **Mode cloud:** diuji dengan server Claude tiruan, belum dengan API key asli.
- **VPN selain Cloudflare WARP:** sebagian VPN diam-diam menelan paket uji aplikasi, sehingga tampak seperti internet mati. Salah satunya membuat build sebelumnya memperbaiki koneksi yang sebenarnya sehat. Kini aplikasi memeriksa lewat jalan kedua. Cara itu lolos di simulasi kami, tetapi belum kami ulangi dengan VPN seperti itu.

#### Tentang gambar-gambar ini

Setiap gambar menampilkan aplikasi yang sebenarnya dengan data rekaman modem yang disebut di atas. Nomor telepon, kartu dan seri, alamat IP serta nomor sel diganti dengan angka karangan. Pesan SMS, profil eSIM, paket 100 GB dan PC yang baru pertama kali dipasangi adalah contoh.

### Satu aplikasi menggantikan banyak alat

| Tugas | Cara biasa | Dengan aplikasi ini |
|---|---|---|
| Driver | Cari driver serial MediaTek lalu pasang manual | Sudah tertanam dan dipasang otomatis |
| Menyambung | Jalankan perintah AT atau skrip sebagai administrator, setiap kali | Otomatis saat PC menyala, dan pulih sendiri |
| Sinyal dan band | Baca `AT+GTCCINFO` dan ketik `AT+GTACT` manual | Grafik langsung, dan kunci band dengan beberapa klik |
| Profil eSIM | Alat LPA terpisah | Sudah tersedia |
| SMS dan USSD | `AT+CMGL` dan `AT+CUSD` di terminal | Percakapan dan sesi USSD |
| Batas kuota | Aplikasi penghitung terpisah | Batas harian dan bulanan dengan pemutusan otomatis |
| Mengatasi masalah | Tebak-tebakan dan utas forum | Pemeriksaan plus Smart AI |

### Mulai dalam tiga langkah

1. **Unduh** berkas `.exe` dari [rilis terbaru](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/releases/latest), atau [build sendiri](#build-dari-kode-sumber).
2. **Jalankan.** Halaman pemasangan memeriksa Windows, modem dan driver. Klik **Pasang sekarang**, lalu setujui permintaan Windows (UAC) satu kali.
3. **Anda online.** Layanan menyambungkan modem sendiri, sekarang dan setiap kali PC dinyalakan ulang, dan ikon tray menampilkan status koneksi.

<p align="center"><img src="docs/screenshots/id/installer.webp" width="100%" alt="Layar pemasangan di PC baru: modem terdeteksi, driver yang belum ada akan dipasang, satu tombol memulai pemasangan"></p>

- **Pembaruan:** jalankan `.exe` yang lebih baru, lalu pilih **Perbarui sekarang**. Pengaturan dan riwayat tetap tersimpan.
- **Copot pemasangan:** Pengaturan Windows → Aplikasi → *Dashboard Fibocom FM350 GL* → Uninstall, atau jalankan exe dengan `--uninstall` (tambahkan `--purge` untuk ikut menghapus data aplikasi). Modem diputus dengan rapi, dan drivernya tetap terpasang.

Program dipasang di `C:\Program Files\Dashboard Fibocom FM350 GL\` dan menyimpan datanya di `C:\ProgramData\Dashboard Fibocom FM350 GL\`.

### Semua kemampuannya

**Koneksi**
- Layanan Windows yang tersambung saat Windows menyala, bahkan sebelum ada yang login, dan setiap kali modem dicolokkan.
- Watchdog yang memeriksa internet tiap 20 detik (bisa diubah) dan memperbaiki bertahap: mengaktifkan ulang sesi data, mendaftar ulang, memulai ulang radio dan, bila Anda izinkan, mereset perangkat USB.
- Berjalan berdampingan dengan Wi-Fi atau Ethernet. Anda yang memilih mana yang didahulukan; modem tetap tersambung sebagai cadangan.
- Akur dengan VPN di atasnya. VPN yang menolak atau menelan paket uji tidak dikira internet mati: aplikasi lalu memeriksa apakah jawaban untuk koneksi Windows sendiri tiba lewat modem.
- APN diambil dari SIM (36 operator di 11 negara sudah dikenal), atau isi sendiri dan diingat per SIM. IPv4, IPv6 atau keduanya, DNS operator atau pilihan Anda, MTU, dan sakelar data roaming.
- Sambung, putus, sambung ulang, mode pesawat, mulai ulang radio, reboot modem dan reset USB.
- Memasang driver bertanda tangan dengan sendirinya, juga saat modem dipindah ke port USB lain.

**Sinyal dan jaringan**
- RSRP, RSRQ, SINR dan skor 0 sampai 100 secara langsung, sel yang melayani dan tetangganya, carrier aggregation, pergantian sel dan suhu modem, dari sepuluh menit sampai 60 hari terakhir.
- Mode jaringan (kombinasi 5G/4G/3G), opsi 5G SA/NSA, kunci untuk setiap band yang disediakan modem, pemindaian operator dan pemilihan operator manual.
- QoS jaringan: kelas QCI dan kecepatan maksimum yang diizinkan jaringan untuk SIM Anda.
- Uji kecepatan beserta riwayatnya, lewat Cloudflare atau server Anda sendiri.

**Pemakaian data**
- Penghitung per jam, hari dan bulan, serta daftar sesi lengkap dengan alasan berakhirnya.
- Paket data per bulan, minggu, hari atau masa aktif, ditambah batas harian. Peringatan pada persentase pilihan Anda, lalu pemberitahuan atau pemutusan.
- Prakiraan yang menyebut tanggal kuota Anda akan habis.
- Cocokkan penghitung dengan angka operator, dan pilih apakah unggahan ikut dihitung.

**SIM dan eSIM**
- Slot fisik selalu ditampilkan sebagai kartu (termasuk kartu eSIM); profil digital yang diunduh ditampilkan sebagai eSIM.
- Memasukkan PIN dan PUK, mengaktifkan/mematikan kunci PIN dan mengganti PIN, lengkap dengan sisa percobaan. PIN bisa disimpan terenkripsi dan dimasukkan otomatis.
- Nomor HP kartu SIM: dibaca dari SIM, diambil dari balasan operator, atau diketik sendiri, dan disamarkan di layar.
- Profil eSIM: tampilkan, aktifkan, nonaktifkan, ganti nama dan hapus, unduh dengan kode aktivasi, penemuan SM-DS dan notifikasi.
- Buku telepon (hanya baca).

**SMS dan USSD**
- Percakapan, pesan panjang, laporan terkirim, hapus dan pusat SMS. Arsip di PC menyimpan setiap pesan, dan bisa mengosongkan memori SIM untuk Anda.
- Pulsa dan kuota lewat layanan SMS operator, bila operatornya menyediakan (Smartfren sudah tersedia).
- Sesi USSD (butuh registrasi IMS, lihat [Keterbatasan yang jujur](#keterbatasan-yang-jujur)).

**Diagnostik**
- Pemeriksaan dan perbaikan cepat sekali klik.
- *Semua data modem*: 57 data dengan perintah AT dan balasan mentahnya.
- Alasan gagal jaringan terakhir, log layanan, dan laporan dukungan yang bisa dilampirkan ke isu: identitas dan alamat IP disamarkan, isi pesan tidak disertakan.
- Terminal AT di samping kamus berisi 101 perintah AT. Terminal melengkapi yang Anda ketik, menjelaskannya sambil Anda mengetik, menunjukkan apakah sebuah perintah hanya membaca atau mengubah sesuatu, dan meminta izin dulu bila perintahnya bisa memutus koneksi, mengunci SIM atau memakan pulsa.

**Smart AI**
- Sistem pakar lokal. Setiap jawaban berasal dari pohon pertanyaan template yang dibangun dari data modem secara langsung, jadi tetap berjalan offline dan tidak mengarang.
- Permainan tanya: Anda memilih pertanyaan berupa tombol, setiap jawaban membuka pertanyaan berikutnya, dan peta penjelajah menghitung topik yang sudah Anda temukan.
- Tindakan yang mengubah sesuatu selalu meminta konfirmasi lebih dulu.
- Mode cloud opsional dengan Claude, memakai API key Anthropic milik Anda sendiri (Pengaturan): ketik pertanyaan apa pun di obrolan, atau minta jawaban lebih dalam untuk pertanyaan template.
- Daftar model diambil langsung dari API Claude untuk kunci Anda: model dan pengaturan baru (seperti tingkat penalaran) muncul sendiri, model yang pensiun menghilang, dan pilihan *selalu yang terbaru* mengikuti setiap lini model. Model yang belum tampil di daftar bisa diisi dengan ID-nya. Setiap permintaan memakai persis yang didukung modelnya, dan model yang pensiun atau tidak tersedia otomatis diganti disertai pemberitahuan.
- Glosarium 172 istilah dalam lima bab: sinyal dan radio, jaringan dan internet, SIM dan identitas, modem beserta Windows dan AI, serta permainannya sendiri. Kamus 101 perintah AT menambah lima bab lagi: setiap perintah yang dikirim aplikasi, dijawab modem atau diterima terminal. Setiap halaman diakhiri daftar katanya sendiri, yang mengutip teks halaman dan membawa Anda ke tempatnya. Pelajaran selalu dijawab di PC, jadi tetap gratis meski mode cloud aktif.

**Otomatisasi dan desktop**
- Hingga 24 jadwal dengan sepuluh tindakan, misalnya sambung ulang, mode pesawat, mulai ulang radio, reboot modem, uji kecepatan atau cek pulsa.
- Notifikasi Windows yang bisa dinyalakan satu per satu: koneksi, SMS, kuota, sinyal lemah, pemulihan dan suhu.
- Ikon tray dengan status koneksi dan menu cepat.
- Level, pangkat dan 44 medali, beberapa di antaranya rahasia, serta riwayat tonggak Anda.
- Tema terang dan gelap, serta pilihan bahasa Inggris/Indonesia (bawaan bahasa Inggris).
- Jendela digambar di kartu grafis tercepat secara bawaan, khusus untuk aplikasi ini. Ubah di Pengaturan → Bahasa & tema → Grafis.

### Kebutuhan sistem

- Windows 10 versi 1809 atau lebih baru, atau Windows 11, 64-bit (x64).
- Modem Fibocom FM350-GL dalam mode USB, misalnya di dalam adaptor M.2 ke USB.
- Microsoft Edge WebView2 Runtime, yang sudah ada di Windows 11 dan Windows 10 terbaru. Tanpa komponen ini, dasbor dibuka di browser.

### Privasi dan keamanan

- **Semuanya berjalan di PC Anda.** Tidak ada telemetri dan tidak ada akun. API layanan hanya mendengarkan di `127.0.0.1` dan memerlukan token per instalasi.
- **Yang keluar ke internet:** pemeriksaan koneksi membuka lalu menutup sambungan ke server publik seperti `1.1.1.1` tanpa mengirim apa pun. Uji kecepatan berbicara dengan Cloudflare atau server Anda sendiri, fungsi eSIM dengan server eSIM operator, dan AI cloud dengan Anthropic, masing-masing hanya saat Anda memakainya.
- **Disamarkan:** IMEI, IMSI, ICCID, EID dan nomor telepon di dasbor, laporan dukungan dan jawaban AI.
- **AI cloud mati secara bawaan.** Bila Anda menyalakannya, Anthropic menerima pertanyaan Anda, status singkat dan hasil yang dicari aplikasi, juga dalam keadaan disamarkan, tanpa alamat IP dan tanpa nomor sel Anda, yang bisa mengungkap lokasi.
- **Dienkripsi:** PIN SIM dan API key yang disimpan, dengan Windows DPAPI.
- **IMEI tidak bisa diubah.** Terminal AT memblokir penulisan IMEI, juga bila disembunyikan di belakang perintah lain pada baris yang sama.
- **Tidak ada yang disembunyikan:** berkas exe tidak di-pack, dikompresi atau diobfuskasi.

### Keterbatasan yang jujur

- **GNSS/GPS:** firmware FM350-GL menjawab `AT+GTGPS?` dengan error, jadi tidak ada fitur lokasi.
- **USSD** butuh registrasi IMS. Bila jaringan tidak meregistrasi IMS (`AT+CIREG?` melaporkan *tidak terdaftar*), kode USSD gagal. Gunakan layanan operator lewat SMS sebagai gantinya.
- **Nomor HP:** banyak kartu SIM tidak menyimpan nomornya sendiri (`AT+CNUM` kosong). Aplikasi lalu mengambilnya dari balasan operator atau Anda bisa mengetiknya.
- **Kartu eSIM atau chip bawaan:** modem tidak bisa membedakan kartu eSIM yang bisa dilepas dengan eUICC yang tersolder, jadi Anda bisa menandai slotnya sendiri.
- **Smart AI** berjalan lokal sebagai sistem pakar berbasis aturan, bukan model bahasa: ia menjawab tombol-tombol pertanyaannya. Pertanyaan yang diketik memerlukan mode cloud (Claude) dengan API key milik Anda; Anthropic menagih pemakaiannya ke akun pemilik kunci.
- **Antivirus:** build baru yang belum ditandatangani bisa memicu deteksi heuristik palsu. Solusi sebenarnya adalah menandatangani build (lihat di bawah). Anda juga bisa melaporkan deteksi palsu ke [Microsoft](https://www.microsoft.com/en-us/wdsi/filesubmission) atau [Avira](https://www.avira.com/en/analysis/submit).

### Tanya jawab

**Windows bilang telah melindungi PC saya. Lalu bagaimana?**
Rilisnya belum ditandatangani, dan Windows memperingatkan program yang belum banyak dijalankan orang. Bandingkan berkasnya dengan SHA-256 yang diterbitkan di sampingnya (di PowerShell: `Get-FileHash .\Dashboard*.exe`). Bila cocok, pilih *More info* → *Run anyway*. Anda juga bisa [membangun programnya sendiri](#build-dari-kode-sumber): commit yang sama menghasilkan berkas yang sama.

**Berapa biayanya?**
Gratis. Hanya AI cloud opsional yang memakai kunci Anthropic Anda sendiri, dan Anthropic menagih pemakaian itu.

**Apakah saya harus paham perintah AT?**
Tidak. Aplikasi yang mengirimkannya untuk Anda. Kalau penasaran, terminalnya mengajari Anda semua 101 perintah.

**Bisa dipakai bersamaan dengan Wi-Fi?**
Bisa. Tentukan di pengaturan mana yang didahulukan Windows. Yang lain mengambil alih saat yang utama terputus.

**Apakah berjalan dengan modem lain, atau dengan FM350-GL di dalam laptop?**
Aplikasi ini dibuat untuk FM350-GL lewat USB. Banyak laptop menyambungkan kartu yang sama lewat PCIe, yang tidak didukung aplikasi ini.

**Bisakah membuka kunci modem atau mengubah IMEI?**
Tidak. Perubahan IMEI ditolak.

### Build dari kode sumber

Dibutuhkan Go 1.27.4 atau lebih baru. `tools\setup-dev.ps1` memasang Go portabel di `%LOCALAPPDATA%\Programs\Go` dan mengunduh modul-modulnya.

```bat
powershell -ExecutionPolicy Bypass -File tools\setup-dev.ps1
build.cmd
```

`build.cmd` menjalankan `go vet` dan pengujian, lalu menghasilkan `dist\Dashboard Fibocom FM350 GL.exe` beserta SHA-256-nya. Di salinan git yang bersih, commit dan versi Go yang sama selalu menghasilkan berkas yang sama. Saat pertama dipakai, skrip ini memasang [go-winres](https://github.com/tc-hib/go-winres) untuk menanamkan ikon, manifest dan informasi versi.

- `build.cmd -SkipTests` membangun tanpa pengujian.
- `build.cmd -Version 2026.12.8` menetapkan nomor versi.
- **Tanda tangan kode:** isi `FM350_SIGN_PFX` (dan `FM350_SIGN_PASSWORD`), atau `FM350_SIGN_THUMBPRINT`. `FM350_SIGN_TIMESTAMP` mengganti server timestamp.
- **Ikon:** `go run ./tools/genicon` membuat `winres\icon*.png`.
- **Pratinjau UI tanpa modem:** `"dist\Dashboard Fibocom FM350 GL.exe" --console --no-modem --data <folder>`. Pratinjau ini bisa berjalan di samping aplikasi yang terpasang. Tanpa `--no-modem`, aplikasi menolak berjalan dua kali selama layanannya aktif, karena port modem hanya bisa dipakai satu program.
- **Uji klik:** `cd tools\uitest`, lalu `go run . -exe "..\..\dist\Dashboard Fibocom FM350 GL.exe" -out report`. Uji ini berjalan tanpa akses modem, perlu sekitar satu jam, dan tidak menyentuh aplikasi yang terpasang.

### Struktur proyek

| Lokasi | Isi |
|---|---|
| `main.go` | Titik masuk: instalasi, layanan, jendela, tray dan mode baris perintah |
| `internal/engine` | Logika koneksi, watchdog, pemakaian, SMS, SIM/eSIM, penjadwal dan pencapaian |
| `internal/modem`, `internal/at` | Perintah AT FM350-GL, pengurai balasan dan port serial |
| `internal/esim` | Pengelolaan profil eSIM (eUICC) lewat kanal AT |
| `internal/ai` | Smart AI: pohon pertanyaan template, glosarium, kamus AT, wawasan dan mode cloud opsional |
| `internal/api`, `internal/web` | API HTTP lokal, event langsung dan dasbor tertanam (HTML/CSS/JS) |
| `internal/privacy` | Menyamarkan yang keluar dari PC: laporan dukungan dan AI cloud |
| `internal/setup`, `internal/service` | Pemasang, pembaruan/copot pemasangan dan layanan Windows |
| `internal/driverpkg` | Driver serial USB MediaTek bertanda tangan yang tertanam |
| `internal/gui`, `internal/winapi` | Jendela WebView2, ikon tray dan pembantu API Windows |
| `internal/config`, `internal/usage`, `internal/store`, `internal/i18n`, … | Pengaturan, penghitung, penyimpanan dan teks Inggris/Indonesia |
| `tools/` | `build.ps1`, `setup-dev.ps1`, `genicon` dan uji klik `uitest` |
| `docs/` | Gambar-gambar di halaman ini, dan `social-preview.png`, kartu untuk tautan yang dibagikan |
| `winres/` | PNG ikon, manifest dan informasi versi |
| `.github/` | Build di GitHub, serta formulir untuk isu dan pull request |
| `LICENSE`, `NOTICE`, `THIRD-PARTY-NOTICES.txt` | Lisensi kodenya, distributornya, dan lisensi pustaka di dalamnya |

Susunan kode dan cara membantu dijelaskan di [CONTRIBUTING.md](CONTRIBUTING.md) dan [internal/README.md](internal/README.md). Semua versi tercatat di [changelog](CHANGELOG.md).

### Lisensi

Kodenya diterbitkan dengan [Apache License 2.0](LICENSE). Anda boleh memakai, mengubah dan membagikannya, juga untuk tujuan komersial. Sertakan [NOTICE](NOTICE) yang memuat nama distributor dan tautan ke repositori ini saat Anda menyebarkannya. Driver MediaTek dan pustaka pihak ketiga tetap memakai ketentuannya masing-masing.

### Kredit

- Terinspirasi dari skrip PowerShell komunitas *Fibocom FM350 Connect for Windows*. Aplikasi ini ditulis ulang sepenuhnya dengan Go.
- Driver serial USB `usb2ser_tm` adalah © MediaTek Inc. dan didistribusikan ulang tanpa perubahan, bersama katalog bertanda tangannya.
- Dibangun dengan [go.bug.st/serial](https://github.com/bugst/go-serial), [go-webview2](https://github.com/jchv/go-webview2), [euicc-go](https://github.com/damonto/euicc-go), [anthropic-sdk-go](https://github.com/anthropics/anthropic-sdk-go) dan [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys). Lisensi semua pustaka di dalam program ada di [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).
- Fibocom dan MediaTek adalah merek dagang pemiliknya masing-masing. Proyek ini tidak berafiliasi dengan mereka.
- Didistribusikan oleh **mohammadfirmansyah** — © 2026. Aplikasi menampilkan baris ini, beserta tautan ke repositori ini, di bagian bawah setiap layar dan installer.

### Bantu sebarkan

Aplikasi ini membuat FM350-GL Anda tetap online? Bantu pemilik FM350-GL lain menemukannya:

- ⭐ **Beri bintang (star) repositori ini** agar makin banyak orang melihatnya.
- 📣 **Bagikan tautannya** di komunitas modem, 5G dan operator Anda.
- 🧪 **[Ceritakan hasil Anda](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/issues/new?template=compatibility_report.yml):** operator, firmware dan kecepatannya. Itulah yang mengubah "belum terbukti" menjadi bukti.
- 🐞 **[Laporkan masalah](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/issues/new?template=bug_report.yml)** dengan melampirkan laporan dukungan dari halaman Diagnostik. Isinya sudah disamarkan dan tanpa isi pesan.
- 🔐 **Menemukan celah keamanan?** Mohon laporkan secara [pribadi](SECURITY.md).
