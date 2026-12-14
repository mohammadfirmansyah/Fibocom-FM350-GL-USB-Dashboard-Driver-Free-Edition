// Command genicon renders the application icon PNGs used by go-winres
// (winres/icon*.png) and, with -preview, a sheet of the tray icon states.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/iconart"
)

func save(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}

func main() {
	out := flag.String("out", "winres", "output folder")
	preview := flag.String("preview", "", "write a preview sheet to this PNG")
	flag.Parse()
	if err := os.MkdirAll(*out, 0o755); err != nil {
		panic(err)
	}
	for _, s := range []int{16, 20, 24, 32, 40, 48, 64, 256} {
		save(filepath.Join(*out, fmt.Sprintf("icon%d.png", s)), iconart.AppIcon(s))
	}
	if *preview != "" {
		states := []string{iconart.StateOK, iconart.StateBusy, iconart.StateIdle, iconart.StateError, iconart.StateOffline}
		sheet := image.NewNRGBA(image.Rect(0, 0, 40+len(states)*5*40, 2*48+256+20))
		draw.Draw(sheet, image.Rect(0, 0, sheet.Bounds().Dx(), 48), &image.Uniform{color.NRGBA{32, 32, 32, 255}}, image.Point{}, draw.Src)
		draw.Draw(sheet, image.Rect(0, 48, sheet.Bounds().Dx(), 96), &image.Uniform{color.NRGBA{243, 243, 243, 255}}, image.Point{}, draw.Src)
		x := 8
		for _, st := range states {
			for lvl := 0; lvl <= 4; lvl++ {
				ic := iconart.TrayIcon(32, st, lvl, lvl == 4)
				draw.Draw(sheet, image.Rect(x, 8, x+32, 40), ic, image.Point{}, draw.Over)
				draw.Draw(sheet, image.Rect(x, 56, x+32, 88), ic, image.Point{}, draw.Over)
				x += 40
			}
			x += 8
		}
		draw.Draw(sheet, image.Rect(8, 104, 8+256, 104+256), iconart.AppIcon(256), image.Point{}, draw.Over)
		draw.Draw(sheet, image.Rect(280, 104, 280+48, 104+48), iconart.AppIcon(48), image.Point{}, draw.Over)
		draw.Draw(sheet, image.Rect(340, 104, 340+16, 104+16), iconart.AppIcon(16), image.Point{}, draw.Over)
		save(*preview, sheet)
	}
}
