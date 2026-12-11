//go:build ignore

// Render the editable SVG to the PNG consumed by MyGo's platform packagers.
// Run from the repository root with: go run ./scripts/icon/main.go
package main

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"log"
	"os"

	"github.com/egoist/mygo/ui"
)

func main() {
	if err := render(); err != nil {
		log.Fatal(err)
	}
}

func render() error {
	data, err := os.ReadFile("resources/icon.svg")
	if err != nil {
		return err
	}
	icon, err := ui.ParseSVG(data)
	if err != nil {
		return err
	}
	if unsupported := icon.Unsupported(); len(unsupported) > 0 {
		return fmt.Errorf("unsupported SVG features: %v", unsupported)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, icon.Image(1024, 1024, color.White)); err != nil {
		return err
	}
	return os.WriteFile("resources/icon.png", out.Bytes(), 0o644)
}
