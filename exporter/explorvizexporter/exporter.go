package explorvizexporter

import (
	"context"
	"fmt"
	"sync"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/plugin/kotel"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/otel/propagation"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"

	"github.com/ExplorViz/otel-collector/common/attrib"
	"github.com/ExplorViz/otel-collector/common/entity"
	"github.com/ExplorViz/otel-collector/exporter/explorvizexporter/internal/encoding"
)

type explorVizExporter struct {
	tracer         trace.Tracer
	tracerProvider trace.TracerProvider
	logger         *zap.Logger
	client         *kgo.Client
	config         Config
	sent           *sentEntities
}

func newExplorVizExporter(cfg *Config, tracerProvider trace.TracerProvider, log *zap.Logger) explorVizExporter {
	return explorVizExporter{
		tracer:         tracerProvider.Tracer("github.com/ExplorViz/otel-collector/exporter/explorvizexporter"),
		tracerProvider: tracerProvider,
		logger:         log,
		config:         *cfg,
		sent:           newSentEntities(cfg.ResendInterval),
	}
}

func (exp *explorVizExporter) start(ctx context.Context, host component.Host) error {
	tracer := kotel.NewTracer(
		kotel.TracerProvider(exp.tracerProvider),
		kotel.TracerPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{})),
	)

	kotelService := kotel.NewKotel(
		kotel.WithTracer(tracer),
	)

	cl, err := kgo.NewClient(
		kgo.SeedBrokers(exp.config.Broker),
		kgo.DefaultProduceTopic(exp.config.Topic),
		kgo.WithHooks(kotelService.Hooks()...),
	)
	if err != nil {
		return fmt.Errorf("unable to initialize kgo client: %v", err)
	}
	exp.client = cl

	return nil
}

func (exp *explorVizExporter) shutdown(ctx context.Context) error {
	if exp.client != nil {
		exp.client.Close()
	}
	return nil
}

func (exp *explorVizExporter) consumeReader(produceCtx context.Context, tr attrib.TelemetryReader, promise func(r *kgo.Record, err error)) error {
	ent, err := entity.FromAttributes(*tr.Attrs)
	if err != nil {
		return fmt.Errorf("failed to reconstruct entity from descriptor map: %w", err)
	}

	if _, ok := ent.(entity.GenericEntity); ok {
		if tr.Metric != nil && !exp.config.MetricsCfg.ProduceGenericEntities {
			return fmt.Errorf("producing generic entities is disabled for metrics")
		}
		if tr.Log != nil && !exp.config.LogsCfg.ProduceGenericEntities {
			return fmt.Errorf("producing generic entities is disabled for logs")
		}
	}

	pb, err := encoding.ToProtobuf(tr, ent)
	if err != nil {
		return fmt.Errorf("failed to convert to protobuf message: %w", err)
	}

	// Equal entities have to be encoded to equal bytes to be recognized as already sent.
	out, err := proto.MarshalOptions{Deterministic: true}.Marshal(pb)
	if err != nil {
		return fmt.Errorf("failed to encode protobuf: %w", err)
	}

	// Most telemetry describes an entity that was sent before. The message holds nothing but
	// the entity, so sending it again would only make the landscape-service repeat its work.
	message := string(out)
	if !exp.sent.markIfDue(message) {
		promise(nil, nil)
		return nil
	}

	exp.client.Produce(produceCtx, &kgo.Record{
		Key:   []byte(pb.GetLandscapeTokenId()),
		Value: out,
	}, func(r *kgo.Record, err error) {
		if err != nil {
			exp.sent.forget(message)
		}
		promise(r, err)
	})

	return nil
}

func (exp *explorVizExporter) consumeTraces(ctx context.Context, td ptrace.Traces) error {
	ctx, span := exp.tracer.Start(ctx, "explorvizexporter.consumeTraces")
	span.SetAttributes(
		semconv.CodeFilePath("github.com/ExplorViz/otel-collector/explorvizexporter/exporter.go"),
		semconv.CodeFunctionName("explorvizexporter.consumeTraces"),
	)
	defer span.End()

	var (
		wg       sync.WaitGroup
		once     sync.Once
		firstErr error
	)
	produceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	promise := func(r *kgo.Record, err error) {
		defer wg.Done()

		if err != nil {
			once.Do(func() {
				firstErr = err
				cancel()
			})
		}
	}

loop:
	for i := 0; i < td.ResourceSpans().Len(); i++ {
		rs := td.ResourceSpans().At(i)
		for j := 0; j < rs.ScopeSpans().Len(); j++ {
			ss := rs.ScopeSpans().At(j)
			for k := 0; k < ss.Spans().Len(); k++ {
				select {
				case <-produceCtx.Done():
					break loop
				default:
				}

				span := ss.Spans().At(k)
				attrs := span.Attributes()
				scope := ss.Scope()
				res := rs.Resource()

				tr := attrib.TelemetryReader{
					Attrs:    &attrs,
					Scope:    &scope,
					Resource: &res,
					Span:     &span,
				}

				wg.Add(1)
				if err := exp.consumeReader(produceCtx, tr, promise); err != nil {
					exp.logger.Warn("skipping entity export for span", zap.Error(err))
					wg.Done()
					continue
				}
			}
		}
	}

	wg.Wait()
	return firstErr
}

func (exp *explorVizExporter) consumeMetrics(ctx context.Context, md pmetric.Metrics) error {
	ctx, span := exp.tracer.Start(ctx, "explorvizexporter.consumeMetrics")
	span.SetAttributes(
		semconv.CodeFilePath("github.com/ExplorViz/otel-collector/explorvizexporter/exporter.go"),
		semconv.CodeFunctionName("explorvizexporter.consumeMetrics"),
	)
	defer span.End()

	var (
		wg       sync.WaitGroup
		once     sync.Once
		firstErr error
	)
	produceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	promise := func(r *kgo.Record, err error) {
		defer wg.Done()

		if err != nil {
			once.Do(func() {
				firstErr = err
				cancel()
			})
		}
	}

loop:
	for i := 0; i < md.ResourceMetrics().Len(); i++ {
		rm := md.ResourceMetrics().At(i)
		res := rm.Resource()
		for j := 0; j < rm.ScopeMetrics().Len(); j++ {
			sm := rm.ScopeMetrics().At(j)
			scope := sm.Scope()
			for k := 0; k < sm.Metrics().Len(); k++ {
				select {
				case <-produceCtx.Done():
					break loop
				default:
				}

				m := sm.Metrics().At(k)

				getReader := func(attrs pcommon.Map) attrib.TelemetryReader {
					return attrib.TelemetryReader{
						Attrs:    &attrs,
						Scope:    &scope,
						Resource: &res,
						Metric:   &m,
					}
				}

				switch m.Type() {
				case pmetric.MetricTypeGauge:
					for l := 0; l < m.Gauge().DataPoints().Len(); l++ {
						dp := m.Gauge().DataPoints().At(l)
						tr := getReader(dp.Attributes())
						wg.Add(1)
						if err := exp.consumeReader(produceCtx, tr, promise); err != nil {
							exp.logger.Warn("skipping entity export for gauge datapoint", zap.Error(err))
							wg.Done()
							continue
						}
					}

				case pmetric.MetricTypeSum:
					for l := 0; l < m.Sum().DataPoints().Len(); l++ {
						dp := m.Sum().DataPoints().At(l)
						tr := getReader(dp.Attributes())
						wg.Add(1)
						if err := exp.consumeReader(produceCtx, tr, promise); err != nil {
							exp.logger.Warn("skipping entity export for sum datapoint", zap.Error(err))
							wg.Done()
							continue
						}
					}
				case pmetric.MetricTypeHistogram:
					for l := 0; l < m.Histogram().DataPoints().Len(); l++ {
						dp := m.Histogram().DataPoints().At(l)
						tr := getReader(dp.Attributes())
						wg.Add(1)
						if err := exp.consumeReader(produceCtx, tr, promise); err != nil {
							exp.logger.Warn("skipping entity export for histogram datapoint", zap.Error(err))
							wg.Done()
							continue
						}
					}
				case pmetric.MetricTypeExponentialHistogram:
					for l := 0; l < m.ExponentialHistogram().DataPoints().Len(); l++ {
						dp := m.ExponentialHistogram().DataPoints().At(l)
						tr := getReader(dp.Attributes())
						wg.Add(1)
						if err := exp.consumeReader(produceCtx, tr, promise); err != nil {
							exp.logger.Warn("skipping entity export for exponential histogram datapoint", zap.Error(err))
							wg.Done()
							continue
						}
					}
				}
			}
		}
	}

	wg.Wait()
	return firstErr
}

func (exp *explorVizExporter) consumeLogs(ctx context.Context, ld plog.Logs) error {
	ctx, span := exp.tracer.Start(ctx, "explorvizexporter.consumeLogs")
	span.SetAttributes(
		semconv.CodeFilePath("github.com/ExplorViz/otel-collector/explorvizexporter/exporter.go"),
		semconv.CodeFunctionName("explorvizexporter.consumeLogs"),
	)
	defer span.End()

	var (
		wg       sync.WaitGroup
		once     sync.Once
		firstErr error
	)
	produceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	promise := func(r *kgo.Record, err error) {
		defer wg.Done()

		if err != nil {
			once.Do(func() {
				firstErr = err
				cancel()
			})
		}
	}

loop:
	for i := 0; i < ld.ResourceLogs().Len(); i++ {
		rl := ld.ResourceLogs().At(i)
		for j := 0; j < rl.ScopeLogs().Len(); j++ {
			sl := rl.ScopeLogs().At(j)
			for k := 0; k < sl.LogRecords().Len(); k++ {
				select {
				case <-produceCtx.Done():
					break loop
				default:
				}

				log := sl.LogRecords().At(k)
				attrs := log.Attributes()
				scope := sl.Scope()
				res := rl.Resource()

				tr := attrib.TelemetryReader{
					Attrs:    &attrs,
					Scope:    &scope,
					Resource: &res,
					Log:      &log,
				}

				wg.Add(1)
				if err := exp.consumeReader(produceCtx, tr, promise); err != nil {
					exp.logger.Warn("skipping entity export for log", zap.Error(err))
					wg.Done()
					continue
				}
			}
		}
	}

	wg.Wait()
	return firstErr
}
