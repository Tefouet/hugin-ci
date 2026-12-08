package main

import (
	"embed"
	"log"
	"runtime"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/paths"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	i18n.Init("")
	if _, err := paths.DataDir(); err != nil {
		log.Fatal(err)
	}

	name := i18n.T("app.name")
	app := application.New(application.Options{
		Name: name,
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "io.github.tefouet.hugin-ci",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window, ok := application.Get().Window.GetByName(name); ok {
					window.UnMinimise()
					window.Show()
					window.Focus()
				}
			},
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:   name,
		Title:  name,
		Width:  1100,
		Height: 720,
		URL:    "/",
	})
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			e.Cancel()
			window.Hide()
		})
	}

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
