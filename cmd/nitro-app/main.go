// nitro-app: desktop front end. A Wails window over core.Service.
package main

import (
	"embed"
	"flag"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend
var assets embed.FS

func main() {
	fake := flag.Bool("fake", false, "use demo data instead of the hardware")
	backend := flag.String("backend", "ades", "hardware backend: ades, or wmi (needs admin)")
	flag.Parse()

	svc, err := newService(*fake, *backend)
	if err != nil {
		fmt.Fprintln(os.Stderr, "nitro-app:", err)
		os.Exit(1)
	}
	app := NewApp(svc, *fake, settingsPath())

	state := options.Normal
	if app.cfg.StartMinimized {
		state = options.Minimised
	}
	err = wails.Run(&options.App{
		Title:            "Nitro",
		Width:            1180,
		Height:           760,
		MinWidth:         880,
		MinHeight:        580,
		WindowStartState: state,
		BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 0},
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
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "nitro-app:", err)
		os.Exit(1)
	}
}
