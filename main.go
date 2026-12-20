package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"bowerbird/core"
	"bowerbird/internal/nsapp"
	"bowerbird/pkg/mcpserver"
	appui "bowerbird/pkg/ui"

	"github.com/nsgo-dev/nsgo"
	nsgocore "github.com/nsgo-dev/nsgo/core"
)

//go:embed assets/tray-icon.png
var trayIconPNG []byte

//go:embed assets/app-icon-rounded.png
var appIconPNG []byte

func maybeRunMCPStdio() bool {
	if len(os.Args) < 2 {
		return false
	}
	switch os.Args[1] {
	case "--mcp-stdio", "mcp-stdio", "mcp":
	default:
		return false
	}

	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	fs.SetOutput(os.Stderr)
	endpoint := fs.String("endpoint", "", "Bowerbird MCP HTTP endpoint URL")
	token := fs.String("token", "", "Optional bearer token for Bowerbird MCP")
	_ = fs.Parse(os.Args[2:])

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := mcpserver.RunStdioBridge(ctx, mcpserver.StdioBridgeConfig{
		Endpoint: *endpoint,
		Token:    *token,
	}); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "bowerbird mcp bridge error: %v\n", err)
		os.Exit(1)
	}
	return true
}

func main() {
	if maybeRunMCPStdio() {
		return
	}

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
