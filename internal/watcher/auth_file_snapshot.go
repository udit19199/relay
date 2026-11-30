package watcher

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	coreauth "github.com/udit19199/relay/internal/service/auth"
	"github.com/udit19199/relay/internal/watcher/synthesizer"
)

func (w *Watcher) SnapshotAuthFile(path string) ([]*coreauth.Auth, error) {
	if w == nil {
		return nil, fmt.Errorf("file auth snapshot is unavailable")
	}
	w.clientsMutex.RLock()
	cfg := w.config
	authDir := w.currentAuthDirLocked()
	w.clientsMutex.RUnlock()
	if cfg == nil || authDir == "" {
		return nil, fmt.Errorf("file auth snapshot is not configured")
	}
	absoluteAuthDir, errAbsAuthDir := filepath.Abs(authDir)
	if errAbsAuthDir != nil {
		return nil, fmt.Errorf("resolve auth directory: %w", errAbsAuthDir)
	}
	absolutePath, errAbsPath := filepath.Abs(path)
	if errAbsPath != nil {
		return nil, fmt.Errorf("resolve auth file path: %w", errAbsPath)
	}
	authDir = filepath.Clean(absoluteAuthDir)
	path = filepath.Clean(absolutePath)
	data, errReadFile := os.ReadFile(path)
	if errReadFile != nil {
		return nil, fmt.Errorf("read auth file: %w", errReadFile)
	}
	return synthesizer.SynthesizeAuthFile(&synthesizer.SynthesisContext{
		Config:            cfg,
		AuthDir:           authDir,
		Now:               time.Now(),
		IDGenerator:       synthesizer.NewStableIDGenerator(),
		StrictFileParsing: true,
	}, path, data)
}
