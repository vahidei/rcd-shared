package kafka

import (
	"context"

	"github.com/vahidei/rcd-shared/go/observability"
	"go.opentelemetry.io/otel/propagation"
)

type Carrier struct {
	GetFunc  func(key string) string
	SetFunc  func(key, value string)
	KeysFunc func() []string
}

func (c Carrier) Get(key string) string {
	if c.GetFunc == nil {
		return ""
	}
	return c.GetFunc(key)
}
func (c Carrier) Set(key, value string) {
	if c.SetFunc != nil {
		c.SetFunc(key, value)
	}
}
func (c Carrier) Keys() []string {
	if c.KeysFunc == nil {
		return nil
	}
	return c.KeysFunc()
}

func Inject(ctx context.Context, p propagation.TextMapPropagator, carrier propagation.TextMapCarrier) {
	p.Inject(ctx, carrier)
}

func InjectContext(ctx context.Context, obs *observability.Observability, carrier propagation.TextMapCarrier) {
	if obs == nil {
		return
	}
	Inject(ctx, obs.Propagator(), carrier)
}

func Extract(ctx context.Context, p propagation.TextMapPropagator, carrier propagation.TextMapCarrier) context.Context {
	return p.Extract(ctx, carrier)
}
