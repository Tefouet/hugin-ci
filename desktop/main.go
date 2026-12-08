package main

import (
	"embed"
	"log"
	"runtime"
	"time"

	"github.com/Tefouet/hugin-ci/desktop/services"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/paths"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[services.LiveState]("live")
	application.RegisterEvent[application.Void]("projects")
	application.RegisterEvent[application.Void]("logTick")
}

func main() {
	i18n.Init("")
	dataDir, err := paths.DataDir()
	if err != nil {
		log.Fatal(err)
	}

	service := newApp(dataDir)
	if lang := service.projects.Prefs()["lang"]; lang != "" {
		i18n.Init(lang)
	}
	name := i18n.T("app.name")
	app := application.New(application.Options{
		Name:       name,
		Services:   []application.Service{application.NewService(service)},
		ShouldQuit: service.shouldQuit,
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
	service.native, service.window = app, window
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		if runtime.GOOS == "linux" {
			app.Quit()
		} else {
			window.Hide()
		}
	})

	t := &tray{app: service, item: app.SystemTray.New(), menu: application.NewMenu()}
	snap, _ := service.live.Tick()
	views, _ := service.Projects() // A settings error is returned by the bound Projects call.
	t.refresh(snap, views)
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		application.InvokeSync(func() { t.updateIcon(trayState(service.Live())) })
		service.poll(t)
	})
	app.Event.OnApplicationEvent(events.Common.ThemeChanged, func(*application.ApplicationEvent) {
		application.InvokeSync(func() { t.updateIcon(trayState(service.Live())) })
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *App) poll(t *tray) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	defer a.live.Close()
	for {
		select {
		case <-a.native.Context().Done():
			return
		case <-a.projectChanges:
			a.native.Event.Emit("projects")
		case <-ticker.C:
			s, changed := a.live.Tick()
			a.native.Event.Emit("logTick")
			if !changed {
				continue
			}
			a.native.Event.Emit("live", s)
		}
		views, _ := a.Projects()
		snap := a.Live()
		relabel := a.relabel.Swap(false)
		application.InvokeSync(func() {
			if relabel {
				t.entries = nil
			}
			t.refresh(snap, views)
		})
	}
}
