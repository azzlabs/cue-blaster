// Command mkicon generates the app's PNG icon from assets/icon.svg.
//
//	go run ./tools/mkicon            # assets/icon.svg → cmd/cueblaster/Icon.png
package main

import (
	"flag"
	"image"
	"image/png"
	"log"
	"os"

	"github.com/fyne-io/oksvg"
	"github.com/srwiley/rasterx"
)

func main() {
	in := flag.String("in", "assets/icon.svg", "SVG di partenza")
	out := flag.String("out", "cmd/cueblaster/Icon.png", "PNG da scrivere")
	size := flag.Int("size", 1024, "lato in pixel")
	flag.Parse()

	icon, err := oksvg.ReadIcon(*in, oksvg.StrictErrorMode)
	if err != nil {
		log.Fatal(err)
	}
	icon.SetTarget(0, 0, float64(*size), float64(*size))
	img := image.NewRGBA(image.Rect(0, 0, *size, *size))
	icon.Draw(rasterx.NewDasher(*size, *size, rasterx.NewScannerGV(*size, *size, img, img.Bounds())), 1)

	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
