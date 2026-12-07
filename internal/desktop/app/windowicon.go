package app

import (
	"log"
	"runtime"

	"github.com/egoist/mygo"

	"mypack.dev/mypack/internal/desktop/assets"
)

// brandWindowIcon is MyPack's dock / taskbar artwork (Linux, Windows).
func brandWindowIcon() []byte { return assets.Brand256 }

// setBrandAppIcon is the application default: Linux gtk_window_set_default_icon
// (the dock tile) and the Windows default window icon. Call it before the
// first window. Unpackaged `go run` / ad-hoc binaries have none, so Linux
// otherwise shows an empty tile. macOS uses the bundled icns instead.
func setBrandAppIcon() {
	// The brand art fills its square; a macOS icon keeps Apple's margin
	// (AppIcon-macOS-1024.png, in the bundle's icns), so setting the art
	// here made MyPack's Dock tile larger than its neighbours.
	if runtime.GOOS == "darwin" {
		return
	}
	png := brandWindowIcon()
	if len(png) == 0 {
		return
	}
	if err := mygo.App.Dock.SetIcon(png); err != nil {
		log.Printf("mypack: dock icon: %v", err)
	}
}

// setWindowIcon puts png on the window's title bar and taskbar button
// (Linux, Windows). macOS windows show no icon of their own.
func setWindowIcon(w *mygo.Window, png []byte) {
	if w == nil || len(png) == 0 {
		return
	}
	if err := w.SetIcon(png); err != nil {
		log.Printf("mypack: window icon: %v", err)
	}
}
