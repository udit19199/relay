package registry

import (
	"context"

	"github.com/udit19199/relay/internal/registry"
)

type RequestEnvelope struct {
	Format    Format
	Model     string
	Stream    bool
	Body      []byte
	ModelInfo *registry.ModelInfo
	Err       error
}

type ResponseEnvelope struct {
	Format Format
	Model  string
	Stream bool
	Body   []byte
	Chunks [][]byte
}

type RequestMiddleware func(ctx context.Context, req RequestEnvelope, next RequestHandler) (RequestEnvelope, error)

type ResponseMiddleware func(ctx context.Context, resp ResponseEnvelope, next ResponseHandler) (ResponseEnvelope, error)

type RequestHandler func(ctx context.Context, req RequestEnvelope) (RequestEnvelope, error)

type ResponseHandler func(ctx context.Context, resp ResponseEnvelope) (ResponseEnvelope, error)

type Pipeline struct {
	registry          *Registry
	requestMiddleware []RequestMiddleware
}

func NewPipeline(registry *Registry) *Pipeline {
	if registry == nil {
		registry = Default()
	}
	return &Pipeline{registry: registry}
}

func (p *Pipeline) TranslateRequest(ctx context.Context, from, to Format, req RequestEnvelope) (RequestEnvelope, error) {
	terminal := func(ctx context.Context, input RequestEnvelope) (RequestEnvelope, error) {
		return p.registry.TranslateRequestEnvelope(ctx, from, to, input), nil
	}

	handler := terminal
	for i := len(p.requestMiddleware) - 1; i >= 0; i-- {
		mw := p.requestMiddleware[i]
		next := handler
		handler = func(ctx context.Context, r RequestEnvelope) (RequestEnvelope, error) {
			return mw(ctx, r, next)
		}
	}

	return handler(ctx, req)
}
