package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"wailsangular/internal/brand"
	"wailsangular/internal/model"
	"wailsangular/internal/notify"
	"wailsangular/internal/portal"
	"wailsangular/internal/storage"
	"wailsangular/internal/store"
	"wailsangular/internal/tunnel"
)

//go:embed frontend/dist
var assets embed.FS

const portalAddr = "127.0.0.1:8787"

func main() {
	configDir, err := os.UserConfigDir()
	if err != nil {
		log.Fatalf("no se pudo obtener el directorio de configuración: %v", err)
	}
	dataDir := resolveDataDir(configDir)
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Fatalf("no se pudo crear el directorio de datos: %v", err)
	}

	st, err := store.Open(filepath.Join(dataDir, "data.db"))
	if err != nil {
		log.Fatalf("no se pudo abrir la base de datos: %v", err)
	}
	stg, err := storage.New(filepath.Join(dataDir, "uploads"))
	if err != nil {
		log.Fatalf("no se pudo preparar el almacenamiento: %v", err)
	}

	_ = st.CleanupReadNotifications(time.Now().AddDate(0, 0, -90))
	notifier := notify.New(st)

	portalSrv, err := portal.New(st, stg, portalAddr)
	if err != nil {
		log.Fatalf("no se pudo preparar el portal: %v", err)
	}
	portalSrv.SetNotifier(notifier)
	portalSrv.SetSharing(false)
	_ = st.DeleteAllSessions()

	quickConfig := filepath.Join(dataDir, "cloudflared-quick.yml")
	if _, statErr := os.Stat(quickConfig); os.IsNotExist(statErr) {
		_ = os.WriteFile(quickConfig, []byte("# Configuración aislada para el quick tunnel\n"), 0o600)
	}
	tunnelMgr := tunnel.New(quickConfig)
	shareSvc := &ShareService{store: st, tunnel: tunnelMgr, portal: portalSrv}
	tunnelSvc := &TunnelService{store: st, tunnel: tunnelMgr, portal: portalSrv, share: shareSvc}

	application.RegisterEvent[model.ShareState]("share-state")
	application.RegisterEvent[model.Notification]("notification")
	application.RegisterEvent[model.UpdateStatus]("update-state")

	updaterSvc := &UpdaterService{}
	app := application.New(application.Options{
		Name:        brand.Name,
		Description: brand.Description,
		Services: []application.Service{
			application.NewService(&UserService{store: st, storage: stg}),
			application.NewService(&ExportService{store: st, storage: stg}),
			application.NewService(&FileService{store: st, storage: stg, notifier: notifier}),
			application.NewService(&ImportService{store: st}),
			application.NewService(&SettingsService{store: st}),
			application.NewService(&NotificationService{store: st}),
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

	if err := updaterSvc.attach(app); err != nil {
		log.Printf("actualizador no disponible: %v", err)
	}

	shareSvc.notify = func(state model.ShareState) {
		app.Event.Emit("share-state", state)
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
		log.Fatal(err)
	}
}

// resolveDataDir returns the generic data directory, migrating the legacy
// Hipertronics folder on first launch. If the rename fails it keeps using the
// legacy path so no data is lost.
func resolveDataDir(configDir string) string {
	target := filepath.Join(configDir, brand.DataDir)
	legacy := filepath.Join(configDir, "hipertronics-usuarios")
	if _, err := os.Stat(target); os.IsNotExist(err) {
		if _, legacyErr := os.Stat(legacy); legacyErr == nil {
			if renameErr := os.Rename(legacy, target); renameErr != nil {
				log.Printf("no se pudo migrar %s a %s: %v", legacy, target, renameErr)
				return legacy
			}
			log.Printf("datos migrados de %s a %s", legacy, target)
		}
	}
	return target
}
