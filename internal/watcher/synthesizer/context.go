package synthesizer

import (
	"time"

	"github.com/udit19199/relay/internal/config"
)

type SynthesisContext struct {
	Config            *config.Config
	AuthDir           string
	Now               time.Time
	IDGenerator       *StableIDGenerator
	StrictFileParsing bool
	IncompleteFiles   map[string]struct{}
}

func (c *SynthesisContext) RecordIncompleteFile(path string) {
	if c == nil || path == "" {
		return
	}
	if c.IncompleteFiles == nil {
		c.IncompleteFiles = make(map[string]struct{})
	}
	c.IncompleteFiles[path] = struct{}{}
}
