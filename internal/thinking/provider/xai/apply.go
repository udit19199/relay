package xai

import (
	"github.com/udit19199/relay/internal/thinking"
	"github.com/udit19199/relay/internal/thinking/provider/codex"
)

type Applier struct {
	codex.Applier
}

var (
	_ thinking.ProviderApplier    = (*Applier)(nil)
	_ thinking.ProviderDocApplier = (*Applier)(nil)
)

func NewApplier() *Applier {
	return &Applier{}
}

func init() {
	thinking.RegisterProvider("xai", NewApplier())
}
