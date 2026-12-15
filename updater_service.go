package main

import (
	"context"
	_ "embed"
	"fmt"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/endpoint"

	"wailsangular/internal/model"
)

const updateManifestURL = "https://github.com/Pacho-Chris/gestion-empleados/releases/latest/download/manifest.json"

//go:embed updater_public_key.pem
var updaterPublicKey []byte

// UpdaterService exposes the Wails updater to the Angular admin UI. Updates
// are driven headless (WindowNone) so the app can render its own Spanish UI.
type UpdaterService struct {
	app *application.App

	mu                 sync.RWMutex
	status             model.UpdateStatus
	pending            *updater.Release
	suppressCheckError bool
}

func (s *UpdaterService) attach(app *application.App) error {
	s.app = app
	provider, err := endpoint.New(endpoint.Config{
		URL:     updateManifestURL,
		Channel: "stable",
	})
	if err != nil {
		return err
	}
	if err := app.Updater.Init(updater.Config{
		CurrentVersion: appVersion(),
		Providers:      []updater.Provider{provider},
		PublicKey:      updaterPublicKey,
		Window:         updater.WindowNone,
	}); err != nil {
		return err
	}

	s.mu.Lock()
	s.status = model.UpdateStatus{
		CurrentVersion: appVersion(),
		State:          string(updater.StateIdle),
		SkippedVersion: app.Updater.SkippedVersion(),
	}
	s.mu.Unlock()

	app.Event.On(updater.EventCheckStarted, func(*application.CustomEvent) {
		s.update(func(st *model.UpdateStatus) {
			st.State = string(updater.StateChecking)
			st.ErrorStage = ""
			st.ErrorMessage = ""
		})
	})
	app.Event.On(updater.EventUpdateAvailable, func(e *application.CustomEvent) {
		rel := releaseFromEvent(e)
		s.mu.Lock()
		s.pending = rel
		s.mu.Unlock()
		s.update(func(st *model.UpdateStatus) {
			st.State = string(updater.StateAvailable)
			st.ErrorStage = ""
			st.ErrorMessage = ""
			st.CheckedAt = nowRFC3339()
			st.ProgressWritten = 0
			st.ProgressRate = 0
			applyReleaseUpdate(st, rel)
			st.ProgressTotal = st.ArtifactSize
		})
	})
	app.Event.On(updater.EventNoUpdate, func(*application.CustomEvent) {
		s.update(func(st *model.UpdateStatus) {
			st.State = string(updater.StateUpToDate)
			st.ErrorStage = ""
			st.ErrorMessage = ""
			st.CheckedAt = nowRFC3339()
			clearAvailableUpdate(st)
		})
	})
	app.Event.On(updater.EventDownloadStarted, func(e *application.CustomEvent) {
		rel := releaseFromEvent(e)
		s.update(func(st *model.UpdateStatus) {
			st.State = string(updater.StateDownloading)
			st.ErrorStage = ""
			st.ErrorMessage = ""
			st.ProgressWritten = 0
			st.ProgressRate = 0
			applyReleaseUpdate(st, rel)
			st.ProgressTotal = st.ArtifactSize
		})
	})
	app.Event.On(updater.EventDownloadProgress, func(e *application.CustomEvent) {
		progress := progressFromEvent(e)
		s.update(func(st *model.UpdateStatus) {
			st.State = string(updater.StateDownloading)
			st.ProgressWritten = progress.Written
			st.ProgressTotal = progress.Total
			st.ProgressRate = progress.Rate
		})
	})
	app.Event.On(updater.EventVerifying, func(e *application.CustomEvent) {
		rel := releaseFromEvent(e)
		s.update(func(st *model.UpdateStatus) {
			st.State = string(updater.StateVerifying)
			applyReleaseUpdate(st, rel)
		})
	})
	app.Event.On(updater.EventInstalling, func(e *application.CustomEvent) {
		rel := releaseFromEvent(e)
		s.update(func(st *model.UpdateStatus) {
			st.State = string(updater.StateInstalling)
			applyReleaseUpdate(st, rel)
		})
	})
	app.Event.On(updater.EventUpdateReady, func(e *application.CustomEvent) {
		rel := releaseFromEvent(e)
		s.update(func(st *model.UpdateStatus) {
			st.State = string(updater.StateReady)
			applyReleaseUpdate(st, rel)
		})
	})
	app.Event.On(updater.EventError, func(e *application.CustomEvent) {
		info := errorFromEvent(e)
		s.mu.RLock()
		suppress := s.suppressCheckError
		s.mu.RUnlock()
		if info.Stage == updater.StageCheck && suppress {
			s.update(func(st *model.UpdateStatus) {
				st.State = string(updater.StateIdle)
				st.ErrorStage = ""
				st.ErrorMessage = ""
				st.CheckedAt = nowRFC3339()
			})
			return
		}
		s.update(func(st *model.UpdateStatus) {
			st.State = string(updater.StateError)
			st.ErrorStage = string(info.Stage)
			st.ErrorMessage = info.Message
		})
	})
	return nil
}

// Status returns the current updater state for the admin UI.
func (s *UpdaterService) Status() model.UpdateStatus {
	s.mu.RLock()
	st := s.status
	s.mu.RUnlock()
	if s.app != nil {
		st.SkippedVersion = s.app.Updater.SkippedVersion()
	}
	return st
}

// Check looks for a newer release and returns the resulting state. It does
// not download or install anything.
func (s *UpdaterService) Check() (model.UpdateStatus, error) {
	return s.check(false)
}

// CheckSilently is used for the startup check. Connection errors are hidden
// so the app does not bother the user when offline.
func (s *UpdaterService) CheckSilently() (model.UpdateStatus, error) {
	return s.check(true)
}

func (s *UpdaterService) check(silent bool) (model.UpdateStatus, error) {
	if s.app == nil {
		return s.Status(), fmt.Errorf("actualizador no configurado")
	}
	s.mu.Lock()
	s.suppressCheckError = silent
	s.mu.Unlock()
	rel, err := s.app.Updater.Check(context.Background())
	s.mu.Lock()
	s.suppressCheckError = false
	s.mu.Unlock()

	if err != nil {
		if silent {
			s.update(func(st *model.UpdateStatus) {
				st.State = string(updater.StateIdle)
				st.ErrorStage = ""
				st.ErrorMessage = ""
				st.CheckedAt = nowRFC3339()
			})
		} else {
			s.update(func(st *model.UpdateStatus) {
				st.State = string(updater.StateError)
				st.ErrorStage = string(updater.StageCheck)
				st.ErrorMessage = err.Error()
			})
		}
		return s.Status(), err
	}

	if rel != nil {
		s.mu.Lock()
		s.pending = rel
		s.mu.Unlock()
		s.update(func(st *model.UpdateStatus) {
			st.State = string(updater.StateAvailable)
			st.ErrorStage = ""
			st.ErrorMessage = ""
			st.CheckedAt = nowRFC3339()
			st.ProgressWritten = 0
			st.ProgressRate = 0
			applyReleaseUpdate(st, rel)
			st.ProgressTotal = st.ArtifactSize
		})
	} else {
		s.update(func(st *model.UpdateStatus) {
			if st.State == string(updater.StateChecking) {
				st.State = string(updater.StateUpToDate)
				st.CheckedAt = nowRFC3339()
				clearAvailableUpdate(st)
			}
		})
	}
	return s.Status(), nil
}

// DownloadAndInstall downloads, verifies and stages the pending update. It
// requires a successful Check first.
func (s *UpdaterService) DownloadAndInstall() (model.UpdateStatus, error) {
	if s.app == nil {
		return s.Status(), fmt.Errorf("actualizador no configurado")
	}
	err := s.app.Updater.DownloadAndInstall(context.Background())
	if err != nil {
		s.update(func(st *model.UpdateStatus) {
			if st.State != string(updater.StateError) {
				st.State = string(updater.StateError)
				if st.ErrorStage == "" {
					st.ErrorStage = string(updater.StageDownload)
				}
				if st.ErrorMessage == "" {
					st.ErrorMessage = err.Error()
				}
			}
		})
	}
	return s.Status(), err
}

// Restart applies the staged update and relaunches the application.
func (s *UpdaterService) Restart() error {
	if s.app == nil {
		return fmt.Errorf("actualizador no configurado")
	}
	if err := s.app.Updater.Restart(context.Background()); err != nil {
		s.update(func(st *model.UpdateStatus) {
			st.State = string(updater.StateError)
			st.ErrorStage = string(updater.StageInstall)
			st.ErrorMessage = err.Error()
		})
		return err
	}
	return nil
}

// SkipVersion remembers the available release as skipped.
func (s *UpdaterService) SkipVersion() (model.UpdateStatus, error) {
	if s.app == nil {
		return s.Status(), fmt.Errorf("actualizador no configurado")
	}
	s.mu.RLock()
	var version string
	if s.pending != nil {
		version = s.pending.Version
	} else {
		version = s.status.AvailableVersion
	}
	s.mu.RUnlock()
	if version == "" {
		return s.Status(), fmt.Errorf("no hay una actualización disponible para omitir")
	}
	s.app.Updater.SkipVersion(version)
	s.mu.Lock()
	s.pending = nil
	s.mu.Unlock()
	s.update(func(st *model.UpdateStatus) {
		st.State = string(updater.StateUpToDate)
		st.SkippedVersion = version
		clearAvailableUpdate(st)
	})
	return s.Status(), nil
}

func (s *UpdaterService) update(fn func(*model.UpdateStatus)) {
	s.mu.Lock()
	fn(&s.status)
	st := s.status
	s.mu.Unlock()
	if s.app != nil {
		s.app.Event.Emit("update-state", st)
	}
}

func applyReleaseUpdate(st *model.UpdateStatus, rel *updater.Release) {
	if rel == nil {
		return
	}
	st.AvailableVersion = rel.Version
	st.ReleaseName = rel.Name
	st.ReleaseNotes = rel.Notes
	if rel.PublishedAt.IsZero() {
		st.PublishedAt = ""
	} else {
		st.PublishedAt = rel.PublishedAt.UTC().Format(time.RFC3339)
	}
	st.ArtifactSize = rel.Artifact.Size
	if st.ProgressTotal == 0 {
		st.ProgressTotal = rel.Artifact.Size
	}
}

func clearAvailableUpdate(st *model.UpdateStatus) {
	st.AvailableVersion = ""
	st.ReleaseName = ""
	st.ReleaseNotes = ""
	st.PublishedAt = ""
	st.ArtifactSize = 0
	st.ProgressWritten = 0
	st.ProgressTotal = 0
	st.ProgressRate = 0
}

func nowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func releaseFromEvent(e *application.CustomEvent) *updater.Release {
	if e == nil {
		return nil
	}
	switch rel := e.Data.(type) {
	case *updater.Release:
		return rel
	case updater.Release:
		return &rel
	default:
		return nil
	}
}

func progressFromEvent(e *application.CustomEvent) updater.Progress {
	if e == nil {
		return updater.Progress{}
	}
	switch p := e.Data.(type) {
	case updater.Progress:
		return p
	case *updater.Progress:
		if p != nil {
			return *p
		}
	}
	return updater.Progress{}
}

func errorFromEvent(e *application.CustomEvent) updater.ErrorInfo {
	if e == nil {
		return updater.ErrorInfo{}
	}
	switch info := e.Data.(type) {
	case updater.ErrorInfo:
		return info
	case *updater.ErrorInfo:
		if info != nil {
			return *info
		}
	}
	return updater.ErrorInfo{}
}
