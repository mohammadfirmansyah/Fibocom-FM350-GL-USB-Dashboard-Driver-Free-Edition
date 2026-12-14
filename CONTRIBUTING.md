# Contributing

Every bit of help counts, and most of it needs no programming.

- **Tell us how it runs for you.** Other operators, firmware versions and Windows 10 are [not proven yet](README.md#what-is-not-proven-yet). A [compatibility report](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/issues/new?template=compatibility_report.yml) takes three minutes.
- **Report a problem** with the [bug form](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/issues/new?template=bug_report.yml) and attach the support report from the Diagnostics page. It is masked and contains no messages.
- **Improve a text.** The app speaks English and Indonesian, and every text stands next to its translation in the code.
- **Report a security problem** privately, see [SECURITY.md](SECURITY.md).

## Set up

You need Windows 10 or 11 and Go 1.27.4 or newer. A modem is not necessary.

```bat
powershell -ExecutionPolicy Bypass -File tools\setup-dev.ps1
build.cmd
```

Look at the interface without a modem, also next to the installed app:

```bat
"dist\Dashboard Fibocom FM350 GL.exe" --console --no-modem --data %TEMP%\fm350-preview
```

How the code is organised is described in [internal/README.md](internal/README.md).

## Rules the tests check

`build.cmd` runs `go vet` and all tests. These ones explain themselves when they fail:

| You add | You also need |
|---|---|
| A text | Both languages, side by side: `i18n.S("Connected", "Terhubung")` in Go, `L('Connected', 'Terhubung')` in JavaScript |
| A technical word or abbreviation | A glossary entry with an essence of its own, and its meaning on every page where it appears |
| An AT command the app sends | An entry in the AT dictionary |

[internal/ai/README.md](internal/ai/README.md) shows how to add a word, a command or a question.

## Rules that protect the users

- Nothing that identifies a person, a SIM or a place leaves the PC unmasked. Use `internal/privacy`.
- The IMEI is never changed, and no command that writes it gets through.
- No telemetry, no accounts, and no file of the interface comes from the internet.
- Whatever changes the modem, costs credit or cuts the connection asks first.
- An assumption is never shown as a fact: show what the modem reports, or say that it is unknown.
- The files in `internal/driverpkg/files` stay exactly as they are. The signed catalog covers every byte.
- The program is never packed, compressed or obfuscated.

## Add your operator

APN, USSD codes and SMS services live in [internal/modem/apn.go](internal/modem/apn.go), keyed by the country and network code of the SIM (MCC and MNC, for example `51001`). Add the APN your operator publishes, and say in the pull request where you found it.

## Pull requests

1. Keep to one topic.
2. Run `build.cmd`. GitHub runs it again on a clean Windows PC.
3. Say how you tested it: with a modem (operator, firmware) or only in the preview.
4. For changes of the interface, add a picture. Cover phone numbers, IP addresses and serial numbers.

By contributing you agree that your work is published under the [Apache License 2.0](LICENSE). Please follow the [code of conduct](CODE_OF_CONDUCT.md).

## Make a release

1. Raise `Version` in `internal/appinfo/appinfo.go` and describe the version in `CHANGELOG.md`.
2. Commit, and wait until the build on GitHub is green.
3. Run `build.cmd` in a clean checkout of that commit, then the [click test](tools/README.md#uitest).
4. Compare the SHA-256 with the one in the summary of the GitHub build. They must be equal.
5. Tag the commit (`v2026.12.8`), and create the release with the `.exe`, its SHA-256 and `THIRD-PARTY-NOTICES.txt`.

---

## Bahasa Indonesia

Setiap bantuan berarti, dan sebagian besar tidak memerlukan pemrograman.

- **Ceritakan hasilnya di tempat Anda.** Operator lain, versi firmware lain dan Windows 10 [belum terbukti](README.md#yang-belum-terbukti). [Laporan kecocokan](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/issues/new?template=compatibility_report.yml) hanya perlu tiga menit.
- **Laporkan masalah** lewat [formulir bug](https://github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/issues/new?template=bug_report.yml) dan lampirkan laporan dukungan dari halaman Diagnostik. Isinya disamarkan dan tanpa isi pesan.
- **Perbaiki teks.** Aplikasi berbahasa Inggris dan Indonesia, dan setiap teks berdampingan dengan terjemahannya di dalam kode.
- **Laporkan masalah keamanan** secara pribadi, lihat [SECURITY.md](SECURITY.md).

**Menyiapkan PC.** Anda memerlukan Windows 10 atau 11 dan Go 1.27.4 atau lebih baru; modem tidak wajib. Jalankan `tools\setup-dev.ps1`, lalu `build.cmd`. Pratinjau tanpa modem memakai `--console --no-modem --data <folder>`.

**Yang diperiksa uji otomatis.** Setiap teks ada dalam dua bahasa, setiap istilah teknis punya penjelasan di glosarium dan artinya di setiap halaman tempat ia muncul, dan setiap perintah AT yang dikirim aplikasi ada di kamus AT. Caranya ada di [internal/ai/README.md](internal/ai/README.md).

**Yang melindungi pengguna.** Data yang menunjuk orang, SIM atau tempat tidak pernah keluar dari PC tanpa disamarkan. IMEI tidak pernah diubah. Tidak ada telemetri. Tindakan yang mengubah modem, memakan pulsa atau memutus koneksi selalu bertanya dulu. Berkas driver tidak boleh berubah satu byte pun.

**Menambah operator Anda.** Isi APN, kode USSD dan layanan SMS di [internal/modem/apn.go](internal/modem/apn.go), dan sebutkan sumbernya di pull request.

Dengan berkontribusi, Anda setuju karya Anda diterbitkan dengan [Apache License 2.0](LICENSE). Mohon ikuti [kode etik](CODE_OF_CONDUCT.md).
