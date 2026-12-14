# The modem driver

The control port of the FM350-GL needs a USB serial driver. The app brings MediaTek's own driver package and installs it with Windows' `pnputil`, during setup and whenever the modem appears on another USB port.

| | |
|---|---|
| Driver | MediaTek `usb2ser_tm`, version 3.22.43.1 of 18 October 2022 |
| Signed by | Microsoft Windows Hardware Compatibility Publisher |
| Changes | None. The files are MediaTek's originals, byte for byte |
| Rights | © MediaTek Inc. The driver is not covered by the [Apache License](../../LICENSE) of this project |
| After removing the app | The driver stays installed |

## Check it yourself

Windows confirms the signature of the catalog, which covers the other files:

```powershell
Get-AuthenticodeSignature internal\driverpkg\files\usb2ser_tm.cat | Format-List Status, SignerCertificate
```

| File | SHA-256 |
|---|---|
| `usb2ser_tm.cat` | `39b8eaa7bcc86e8b9ab19f00755852f04a31a79992b95ae06606dc6383352197` |
| `usb2ser_tm.inf` | `86254f45d729fd787650ede591412d64d61da1fbc80f7a03ec44a876e2401509` |
| `x64/usb2ser_tm.sys` | `2292b04b4d0c0659257078e2480d0a49fb5672ce9c4ff8461ade1504ebecdeaa` |
| `x86/usb2ser_tm.sys` | `7dbb1edd585c5e49a8e7db05a2100b165436e3bd9cceb4d82c7dcf473624e5ca` |

Never change anything in [`files`](files), not even a line ending: one different byte makes the signature invalid, and Windows refuses the driver. `.gitattributes` keeps git from touching them.

---

**Bahasa Indonesia.** Port kendali FM350-GL memerlukan driver serial USB. Aplikasi membawa paket driver asli MediaTek (`usb2ser_tm` versi 3.22.43.1) dan memasangnya dengan `pnputil` milik Windows. Berkasnya tidak diubah satu byte pun, dan tanda tangannya dari Microsoft Windows Hardware Compatibility Publisher. Driver ini hak cipta MediaTek Inc. dan tidak termasuk dalam lisensi Apache proyek ini. Jangan mengubah isi folder `files`: satu byte berbeda membuat tanda tangannya tidak sah.
