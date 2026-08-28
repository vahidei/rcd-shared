package kafka

import (
	"context"
	"testing"

	"github.com/vahidei/rcd-shared/go/observability/testutil"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

func TestInjectExtractPreservesTraceContext(t *testing.T) {
	id := trace.TraceID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	sid := trace.SpanID{1, 2, 3, 4, 5, 6, 7, 8}
	parent := trace.NewSpanContext(trace.SpanContextConfig{TraceID: id, SpanID: sid, TraceFlags: trace.FlagsSampled})
	ctx := trace.ContextWithSpanContext(context.Background(), parent)

	carrier := testutil.NewMapCarrier()
	prop := propagation.TraceContext{}
	Inject(ctx, prop, carrier)

	got := trace.SpanContextFromContext(Extract(context.Background(), prop, carrier))
	if !got.IsValid() {
		t.Fatal("extracted context is invalid")
	}
	if got.TraceID() != id {
		t.Fatalf("trace id mismatch: got %s want %s", got.TraceID(), id)
	}
	if got.SpanID() != sid {
		t.Fatalf("span id mismatch: got %s want %s", got.SpanID(), sid)
	}
}
