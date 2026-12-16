package service

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

// UpdaterService configures the Wails updater against GitHub Releases and
// opens the built-in updater window when the user asks for updates.
type UpdaterService struct {
	version string
}

func NewUpdaterService(version string) *UpdaterService {
	return &UpdaterService{version: version}
}

// AttachUpdater configures the Wails updater during app startup. It is a
// package function rather than a service method so it is not exposed as a
// frontend binding.
func AttachUpdater(app *application.App, version string) error {
	gh, err := github.New(github.Config{
		Repository:    "Pacho-Chris/gestion-empleados",
		ChecksumAsset: "SHA256SUMS",
	})
	if err != nil {
		return err
	}
	return app.Updater.Init(updater.Config{
		CurrentVersion: version,
		Providers:      []updater.Provider{gh},
	})
}

// CheckForUpdates runs the updater check and opens the built-in Wails update
// window, which handles download, verification, install, skip and restart.
func (s *UpdaterService) CheckForUpdates() error {
	return application.Get().Updater.CheckAndInstall(context.Background())
}
