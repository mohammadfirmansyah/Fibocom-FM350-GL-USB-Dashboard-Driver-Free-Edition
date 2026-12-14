# Security

## Report a weakness

Please do not open a public issue for a security problem. Use the private form instead: [Security → Report a vulnerability](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/security/advisories/new). Only the maintainer can read it.

Helpful in a report: the version (Settings → App), what an attacker needs (the same PC, the same network, a file the user opens), the steps, and what they gain. Leave out your IMEI, ICCID, phone number and API keys.

This project is maintained by one person, so please allow some days for an answer. Fixes go into the [latest release](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/releases/latest); older versions are not maintained.

## Check your download

The program is not signed yet. Two things let you check it:

- **The SHA-256** on the release page must match the file you have. In PowerShell: `Get-FileHash .\Dashboard*.exe`.
- **The build is reproducible.** The same commit, built with the same Go version, gives the same file. See [Build from source](README.md#build-from-source).

## What protects you

| Part | How it is protected |
|---|---|
| Local API | It listens on `127.0.0.1` only. Every request that reads or changes something needs a random token of this installation, and requests with a foreign `Host` or `Origin` are refused. |
| Dashboard | It loads nothing from the internet. A content security policy allows only the app's own files. |
| Saved secrets | The SIM PIN, the APN password and the Claude API key are encrypted with Windows DPAPI. |
| Identifiers | The IMEI, IMSI, ICCID, EID and phone numbers are masked on screen, in the support report and in everything sent to the optional cloud AI. |
| IMEI | Writing it is refused, also inside a chained command. |
| AT terminal | Commands that could cut the connection, lock the SIM or cost credit ask first. |
| Driver | MediaTek's original files, unchanged. Windows checks their signature before it installs them. |
| Program file | Not packed, compressed or obfuscated, and it sends no telemetry. |

The service runs as `LocalSystem`, because it configures the network adapter and installs the driver. That is why a weakness in the local API or in the installer is the most serious kind of report here.

---

## Bahasa Indonesia

### Laporkan kelemahan

Jangan membuat isu publik untuk masalah keamanan. Pakai formulir pribadi: [Security → Report a vulnerability](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/security/advisories/new). Hanya pengelola yang bisa membacanya.

Yang membantu: versinya (Pengaturan → Aplikasi), apa yang dibutuhkan penyerang (PC yang sama, jaringan yang sama, berkas yang dibuka pengguna), langkah-langkahnya, dan apa yang didapatnya. Jangan sertakan IMEI, ICCID, nomor telepon dan API key Anda.

Proyek ini dikelola satu orang, jadi mohon beri waktu beberapa hari untuk jawabannya. Perbaikan masuk ke [rilis terbaru](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/releases/latest); versi lama tidak dirawat lagi.

### Periksa unduhan Anda

Programnya belum ditandatangani. Dua hal ini bisa Anda periksa sendiri:

- **SHA-256** di halaman rilis harus sama dengan berkas Anda. Di PowerShell: `Get-FileHash .\Dashboard*.exe`.
- **Build-nya bisa diulang.** Commit yang sama, dibangun dengan versi Go yang sama, menghasilkan berkas yang sama. Lihat [Build dari kode sumber](README.md#build-dari-kode-sumber).

### Yang melindungi Anda

- **API lokal** hanya mendengarkan di `127.0.0.1`, memerlukan token acak per instalasi, dan menolak permintaan dengan `Host` atau `Origin` asing.
- **Dasbor** tidak memuat apa pun dari internet.
- **PIN SIM, kata sandi APN dan API key Claude** dienkripsi dengan Windows DPAPI.
- **IMEI, IMSI, ICCID, EID dan nomor telepon** disamarkan di layar, di laporan dukungan dan di semua yang dikirim ke AI cloud opsional.
- **Penulisan IMEI ditolak**, juga di dalam perintah berantai. Perintah AT yang berisiko meminta izin lebih dulu.
- **Driver** adalah berkas asli MediaTek tanpa perubahan. Windows memeriksa tanda tangannya sebelum memasangnya.
- **Berkas program** tidak di-pack, dikompresi atau diobfuskasi, dan tidak mengirim telemetri.
