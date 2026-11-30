package main

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"ja-service-bus-ui/internal/selfupdate"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Version is the build's version, stamped at link time.
func (a *App) Version() string { return version }

// CheckUpdate reports the newest GitHub release.
func (a *App) CheckUpdate() (selfupdate.Release, error) {
	r, err := a.updates.Check(a.context(), version)
	if err != nil {
		slog.Warn("update check failed", "current", version, "error", err)
		return r, err
	}
	slog.Info("update check", "current", r.Current, "latest", r.Latest, "newer", r.Newer)
	return r, nil
}

// DownloadUpdate fetches and verifies the newest release next to the running
// exe without touching it. ApplyUpdate installs it when the user is ready.
func (a *App) DownloadUpdate() (selfupdate.Release, error) {
	if !selfupdate.IsRelease(version) {
		return selfupdate.Release{}, errors.New("this build is not a release, so it cannot update itself")
	}
	exe, err := executable()
	if err != nil {
		return selfupdate.Release{}, err
	}
	start := time.Now()
	r, err := a.updates.Stage(a.context(), version, exe)
	if err != nil {
		slog.Error("update download failed", "current", version, "error", err)
		return r, err
	}
	slog.Info("update staged", "latest", r.Latest, "duration", time.Since(start).Round(time.Millisecond))
	return r, nil
}

// ApplyUpdate quits once the staged exe is in place; main starts it after Wails
// has shut down, so the two never hold the window at once.
func (a *App) ApplyUpdate() error {
	if !selfupdate.IsRelease(version) {
		return errors.New("this build is not a release, so it cannot update itself")
	}
	exe, err := executable()
	if err != nil {
		return err
	}
	if err := selfupdate.Install(exe); err != nil {
		slog.Error("update apply failed", "error", err)
		return err
	}
	slog.Info("update applied, quitting to relaunch", "from", version)
	a.relaunch = exe
	runtime.Quit(a.context())
	return nil
}

func executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}
