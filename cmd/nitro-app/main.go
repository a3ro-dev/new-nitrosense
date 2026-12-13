// nitro-app: desktop front end. A Wails window over core.Service.
package main

import (
	"embed"
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func main() {
	devFake := flag.Bool("dev-fake", false, "development only: run on the demo service instead of the hardware")
	backend := flag.String("backend", "", "hardware backend: linux (default on Linux), ades (default on Windows), or wmi")
	background := flag.Bool("background", false, "start hidden; used at login so the fan mode runs without a window")
	flag.Parse()

	svc, err := newService(*devFake, *backend)
	if err != nil {
		fail(err) // windowed build: stderr goes nowhere, so show a dialog
	}
	app := NewApp(svc, *devFake, settingsPath())

	state := options.Normal
	if app.cfg.StartMinimized {
		state = options.Minimised
	}
	bg := &options.RGBA{R: 0, G: 0, B: 0, A: 0}
	if runtime.GOOS != "windows" {
		bg = &options.RGBA{R: 11, G: 11, B: 12, A: 255}
	}
	err = wails.Run(&options.App{
		Title:            "Nitro",
		Width:            1280,
		Height:           800,
		MinWidth:         900,
		MinHeight:        600,
		Frameless:        true, // the page draws its own title bar; resizing still works from the edges
		WindowStartState: state,
		StartHidden:      *background,
		// Closing hides the window; the fan controller keeps running. Quit lives in Settings.
		HideWindowOnClose: true,
		// The NitroSense key launches us again; bring the running window forward instead.
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "6f1d3c2e-8a54-4f0b-9c7e-2b9e5d1a7c40",
			OnSecondInstanceLaunch: app.onSecondInstance,
		},
		BackgroundColour: bg,
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind:             []interface{}{app},
		Windows: &windows.Options{
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			BackdropType:         windows.Mica,
			Theme:                windows.SystemDefault,
			DisablePinchZoom:     true,
		},
		Linux: &linux.Options{
			Icon:                appIcon,
			ProgramName:         "Nitro",
			WindowIsTranslucent: false,
		},
	})
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "nitro-app:", err)
	errorBox("Nitro couldn't start", err.Error())
	os.Exit(1)
}
