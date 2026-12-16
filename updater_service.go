package main

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

// UpdaterService configures the Wails updater against GitHub Releases and
// opens the built-in updater window when the user asks for updates.
type UpdaterService struct{}

func (s *UpdaterService) attach(app *application.App) error {
	gh, err := github.New(github.Config{
		Repository:    "Pacho-Chris/gestion-empleados",
		ChecksumAsset: "SHA256SUMS",
	})
	if err != nil {
		return err
	}
	return app.Updater.Init(updater.Config{
		CurrentVersion: appVersion(),
		Providers:      []updater.Provider{gh},
	})
}

// CheckForUpdates runs the updater check and opens the built-in Wails update
// window, which handles download, verification, install, skip and restart.
func (s *UpdaterService) CheckForUpdates() error {
	return application.Get().Updater.CheckAndInstall(context.Background())
}
