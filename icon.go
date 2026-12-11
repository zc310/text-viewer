package main

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed resources/icon.png
var iconPNG []byte

var aboutIcon = sync.OnceValue(func() *ui.Bitmap {
	icon, err := ui.DecodeBitmapScaled(iconPNG, 128)
	if err != nil {
		panic(err)
	}
	return icon
})
