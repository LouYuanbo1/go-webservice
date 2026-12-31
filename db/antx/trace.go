package antx

import (
	"context"
	"errors"

	"github.com/LouYuanbo1/go-webservice/trace"
	"github.com/skudra-go/ant"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	oteltrace "go.opentelemetry.io/otel/trace"
)

func startSpan(ctx context.Context, method string) (context.Context, oteltrace.Span) {
	tracer := trace.TracerFromContext(ctx)
	start, span := tracer.Start(ctx, method, oteltrace.WithSpanKind(oteltrace.SpanKindClient))
	span.SetAttributes(attribute.Key("antx.method").String(method))

	return start, span
}

func endSpan(span oteltrace.Span, err error) {
	defer span.End()

	if err == nil || errors.Is(err, ant.ErrNotFound) {
		span.SetStatus(codes.Ok, "")
		return
	}

	span.SetStatus(codes.Error, err.Error())
	span.RecordError(err)
}
