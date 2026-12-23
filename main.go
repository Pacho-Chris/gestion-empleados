package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Pacho-Chris/gestion-empleados/internal/app"
	"github.com/Pacho-Chris/gestion-empleados/internal/backup"
	"github.com/Pacho-Chris/gestion-empleados/internal/brand"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/notify"
	"github.com/Pacho-Chris/gestion-empleados/internal/portal"
	"github.com/Pacho-Chris/gestion-empleados/internal/service"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
	"github.com/Pacho-Chris/gestion-empleados/internal/tunnel"
)

//go:embed frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

const portalAddr = "127.0.0.1:8787"

func main() {
	configDir, err := os.UserConfigDir()
	if err != nil {
		failStartup("", "No se pudo obtener el directorio de configuración: %v", err)
	}
	dataDir := app.ResolveDataDir(configDir)
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		failStartup(dataDir, "No se pudo crear el directorio de datos %s: %v", dataDir, err)
	}

	restoreMarker, restored, err := backup.ApplyPendingRestore(dataDir)
	if err != nil {
		failStartup(dataDir, "No se pudo aplicar la restauración pendiente: %v", err)
	}

	dbPath := filepath.Join(dataDir, "data.db")
	st, err := store.Open(dbPath)
	if err != nil {
		failStartup(dataDir, "No se pudo abrir la base de datos %s:\n%v\n\nSi es una base de una versión anterior o de pruebas, respáldala y elimínala para empezar de nuevo.", dbPath, err)
	}
	if restored {
		_ = st.AddAudit("system", "backup.restore", "backup", restoreMarker.Source)
	}
	stg, err := storage.New(filepath.Join(dataDir, "uploads"))
	if err != nil {
		failStartup(dataDir, "No se pudo preparar el almacenamiento de documentos: %v", err)
	}

	_ = st.CleanupReadNotifications(time.Now().AddDate(0, 0, -90))
	notifier := notify.New(st)

	portalSrv, err := portal.New(st, stg, portalAddr)
	if err != nil {
		failStartup(dataDir, "No se pudo preparar el portal: %v", err)
	}
	portalSrv.SetNotifier(notifier)
	portalSrv.SetSharing(false)
	_ = st.DeleteAllSessions()

	quickConfig := filepath.Join(dataDir, "cloudflared-quick.yml")
	if _, statErr := os.Stat(quickConfig); os.IsNotExist(statErr) {
		_ = os.WriteFile(quickConfig, []byte("# Configuración aislada para el quick tunnel\n"), 0o600)
	}
	tunnelMgr := tunnel.New(quickConfig)
	var wailsApp *application.App
	shareSvc := service.NewShareService(st, tunnelMgr, portalSrv, func(state model.ShareState) {
		if wailsApp != nil {
			wailsApp.Event.Emit("share-state", state)
		}
	})
	tunnelSvc := service.NewTunnelService(st, tunnelMgr, portalSrv, shareSvc)
	currentVersion := appVersion()
	backupSvc := service.NewBackupService(st, stg, dataDir, currentVersion, func() {
		go func() {
			time.Sleep(1500 * time.Millisecond)
			if wailsApp != nil {
				wailsApp.Quit()
			}
		}()
	})

	application.RegisterEvent[model.ShareState]("share-state")
	application.RegisterEvent[model.Notification]("notification")

	updaterSvc := service.NewUpdaterService()
	app := application.New(application.Options{
		Name:        brand.Name,
		Description: brand.Description,
		Icon:        appIcon,
		Services: []application.Service{
			application.NewService(service.NewUserService(st, stg)),
			application.NewService(service.NewExportService(st, stg)),
			application.NewService(service.NewDashboardService(st)),
			application.NewService(backupSvc),
			application.NewService(service.NewFileService(st, stg, notifier)),
			application.NewService(service.NewImportService(st)),
			application.NewService(service.NewSettingsService(st)),
			application.NewService(service.NewNotificationService(st)),
			application.NewService(shareSvc),
			application.NewService(tunnelSvc),
			application.NewService(updaterSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	wailsApp = app
	if err := service.AttachUpdater(wailsApp, currentVersion); err != nil {
		log.Printf("actualizador no disponible: %v", err)
	}

	notifier.SetAdminHook(func(item model.Notification) {
		app.Event.Emit("notification", item)
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            brand.Name + " — " + brand.Tagline,
		Width:            1280,
		Height:           840,
		MinWidth:         1024,
		MinHeight:        640,
		BackgroundColour: application.NewRGB(255, 255, 255),
		URL:              "/",
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
	})

	if err := portalSrv.Start(); err != nil {
		log.Printf("portal no disponible en %s: %v", portalAddr, err)
	}

	app.OnShutdown(func() {
		_ = shareSvc.StopSharing()
		portalSrv.Stop()
		_ = st.Close()
	})

	if err := app.Run(); err != nil {
		failStartup(dataDir, "La aplicación se cerró con un error inesperado: %v", err)
	}
}
