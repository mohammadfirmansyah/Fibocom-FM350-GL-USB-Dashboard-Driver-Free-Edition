# Tools

| Tool | What it does |
|---|---|
| [`build.ps1`](build.ps1) | Checks, tests and builds the app. `build.cmd` in the main folder calls it. |
| [`setup-dev.ps1`](setup-dev.ps1) | Prepares a PC: Go, go-winres, the WebView2 Runtime and the Go modules. |
| [`genicon`](genicon) | Draws the app icons into `winres`. |
| [`uitest`](uitest) | Clicks through the whole app and writes a report. |

## build

```bat
build.cmd
build.cmd -SkipTests
build.cmd -Version 2026.12.8
build.cmd -Out C:\somewhere\app.exe
```

It writes `dist\Dashboard Fibocom FM350 GL.exe` and its SHA-256.

**The build is reproducible.** In a clean checkout the program carries the time and the id of the commit, not the time of the build. The same commit, built with the same Go version, gives the same SHA-256 on every PC. The [build on GitHub](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/actions/workflows/build.yml) shows its SHA-256 in the summary, so you can compare.

To sign the program, set `FM350_SIGN_PFX` (and `FM350_SIGN_PASSWORD`) or `FM350_SIGN_THUMBPRINT` before you start the build. `FM350_SIGN_TIMESTAMP` names another timestamp server.

## setup-dev

```bat
powershell -ExecutionPolicy Bypass -File tools\setup-dev.ps1
```

It installs only what is missing, checks the SHA-256 of the Go download and needs no administrator rights for Go.

## genicon

```bat
go run ./tools/genicon
go run ./tools/genicon -preview icons.png
```

The second line also draws a sheet with the states of the tray icon.

## uitest

It opens every page in Microsoft Edge without a window, presses the buttons in English and in Indonesian, follows the dialogs, and writes down messages, errors and failed requests. It also measures at six window sizes whether something is wider than the window, cut off or covered.

```bat
cd tools\uitest
go run . -exe "..\..\dist\Dashboard Fibocom FM350 GL.exe" -out report
```

The app runs without modem access in a folder of its own, so the installed app and your connection are left alone. Buttons that would change the PC, such as *Uninstall*, are left out.

| Option | Meaning |
|---|---|
| `-pages home,signal` | Only these pages |
| `-click=false` | Do not press buttons: 5 minutes instead of about an hour |
| `-click-id=false` | Press the buttons in English only |
| `-shots=false` | No pictures |
| `-edge <path>` | Another Edge |
| `-setup-url <address>` | Test the setup screen instead |

The setup screen is served by a test whose administrator prompt always cancels, so nothing gets installed:

```bat
set FM350_SETUP_PREVIEW=15m
go test ./internal/setup -run TestPreview -v -timeout 20m
```

It prints an address. Give that address to `-setup-url` in a second console.

---

**Bahasa Indonesia.** `build.ps1` memeriksa, menguji dan membangun aplikasi; commit yang sama dengan versi Go yang sama selalu menghasilkan SHA-256 yang sama. `setup-dev.ps1` menyiapkan PC dan hanya memasang yang belum ada. `genicon` menggambar ikon. `uitest` membuka setiap halaman di Microsoft Edge, menekan tombol-tombolnya dalam dua bahasa, lalu menulis laporan; aplikasinya berjalan tanpa akses modem, jadi aplikasi yang terpasang dan koneksi Anda tidak tersentuh.
