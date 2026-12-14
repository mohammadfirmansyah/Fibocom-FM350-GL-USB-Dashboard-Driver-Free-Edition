# Icon, manifest and version information

Windows shows these in Explorer, in the taskbar and under *Properties*. `build.cmd` puts them into the executable with [go-winres](https://github.com/tc-hib/go-winres).

| File | Contents |
|---|---|
| `icon16.png` to `icon256.png` | The app icon in eight sizes, drawn by `go run ./tools/genicon` |
| `winres.json` | Which icon is used, the manifest (Windows 10 or newer, sharp on every screen, no administrator rights by default) and the version information |

The version in `winres.json` is only a placeholder. The build takes the real one from `internal/appinfo/appinfo.go`.

Change the icon in [`internal/iconart`](../internal/iconart), not here: the next run of `genicon` overwrites the pictures.

---

**Bahasa Indonesia.** Folder ini berisi ikon, manifest dan informasi versi yang ditanamkan `build.cmd` ke dalam berkas program. Ikonnya digambar oleh `tools/genicon`, jadi ubah gambarnya di `internal/iconart`, bukan di sini.
