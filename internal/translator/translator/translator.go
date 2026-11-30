package translator

import (
	"context"

	"github.com/udit19199/relay/internal/interfaces"
	translatorreg "github.com/udit19199/relay/internal/translator/registry"
)

var registry = translatorreg.Default()

func Register(from, to string, request interfaces.TranslateRequestFunc, response interfaces.TranslateResponse) {
	registry.Register(translatorreg.FromString(from), translatorreg.FromString(to), request, response)
}

func Request(from, to, modelName string, rawJSON []byte, stream bool) []byte {
	return registry.TranslateRequest(translatorreg.FromString(from), translatorreg.FromString(to), modelName, rawJSON, stream)
}

func ResponseNonStream(from, to string, ctx context.Context, modelName string, originalRequestRawJSON, requestRawJSON, rawJSON []byte, param *any) []byte {
	return registry.TranslateNonStream(ctx, translatorreg.FromString(from), translatorreg.FromString(to), modelName, originalRequestRawJSON, requestRawJSON, rawJSON, param)
}
