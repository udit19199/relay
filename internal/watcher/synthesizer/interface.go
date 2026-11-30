package synthesizer

import (
	coreauth "github.com/udit19199/relay/internal/service/auth"
)

type AuthSynthesizer interface {
	Synthesize(ctx *SynthesisContext) ([]*coreauth.Auth, error)
}
