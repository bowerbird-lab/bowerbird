package main

import (
	_ "embed"
	"log"
	"runtime"

	"bowerbird/core"
	"bowerbird/internal/nsapp"
	appui "bowerbird/pkg/ui"

	"github.com/nsgo-dev/nsgo"
	nsgocore "github.com/nsgo-dev/nsgo/core"
)

//go:embed assets/tray-icon.png
var trayIconPNG []byte

//go:embed assets/app-icon-rounded.png
var appIconPNG []byte

func main() {
	sessionName := "nsgo-desktop"
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		sessionName = "nsgo-mobile"
	}
	logPath := core.StartAppLogSession(sessionName)
	log.Printf("[NSGo] log file: %s", logPath)

	mgr := core.NewLibraryManager()
	defer func() {
		if err := mgr.CloseLibrary(); err != nil {
			log.Printf("[NSGo] library manager close error: %v", err)
		}
	}()

	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)

	runOpts := []nsgo.Option{
		nsgo.WindowSize(1280, 800),
		nsgo.WindowConstraints(nsgocore.WindowConstraints{
			MinWidth:  360,
			MinHeight: 560,
		}),
	}
	for name, factory := range appui.NativeComponents() {
		runOpts = append(runOpts, nsgo.Component(name, factory))
	}

	nsgo.Run(func(app *nsgocore.Scope) {
		host := nsapp.NewHost(app, mgr, svc, nsapp.HostAssets{
			TrayIcon: trayIconPNG,
			AppIcon:  appIconPNG,
		})
		core.AttachHost(svc, host)
		core.SetLogHost(host)
		host.Start()
	}, runOpts...)
}
