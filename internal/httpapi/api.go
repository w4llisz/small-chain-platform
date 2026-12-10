// Package httpapi exposes the task lifecycle without owning engine state.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/w4llisz/small-chain-platform/internal/jobs"
	"github.com/w4llisz/small-chain-platform/internal/postgres"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type API struct {
	backend      jobBackend
	stats        func() jobs.Stats
	jobCounts    func(context.Context) (postgres.JobCounts, error)
	storage      string
	log          *slog.Logger
	mux          *http.ServeMux
	accepting    atomic.Bool
	requests     atomic.Uint64
	serverErrors atomic.Uint64
	sequence     atomic.Uint64
	tracer       trace.Tracer
	propagator   propagation.TextMapPropagator
}

type Option func(*API)

// WithTracing enables admission spans and W3C trace-context extraction.
func WithTracing(tracer trace.Tracer, propagator propagation.TextMapPropagator) Option {
	return func(api *API) {
		if tracer != nil {
			api.tracer = tracer
		}
		if propagator != nil {
			api.propagator = propagator
		}
	}
}

func New(engine *jobs.Engine, logger *slog.Logger, options ...Option) *API {
	return newAPI(memoryBackend{engine: engine}, engine.Stats, nil, "memory", logger, options...)
}

// NewPostgres exposes durable admission, reads and cancellation. Store.Submit
// commits before returning, so HTTP 202 means the job is durable. Migrations and
// worker execution remain separate process responsibilities.
func NewPostgres(store *postgres.Store, logger *slog.Logger, options ...Option) *API {
	return newAPI(postgresBackend{store: store}, nil, store.CountJobsByState, "postgres", logger, options...)
}

func newAPI(backend jobBackend, stats func() jobs.Stats, jobCounts func(context.Context) (postgres.JobCounts, error), storage string, logger *slog.Logger, options ...Option) *API {
	noop := trace.NewNoopTracerProvider()
	a := &API{
		backend: backend, stats: stats, jobCounts: jobCounts, storage: storage, log: logger,
		tracer: noop.Tracer("small-chain-disabled"), propagator: propagation.TraceContext{},
	}
	for _, option := range options {
		option(a)
	}
	a.accepting.Store(true)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/jobs", a.submit)
	mux.HandleFunc("GET /v1/jobs", a.list)
	mux.HandleFunc("GET /v1/jobs/{id}", a.get)
	mux.HandleFunc("GET /v1/jobs/{id}/events", a.events)
	mux.HandleFunc("POST /v1/jobs/{id}/cancel", a.cancel)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if !a.accepting.Load() {
			writeError(w, http.StatusServiceUnavailable, "draining", "engine is draining")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if err := a.backend.Ready(ctx); err != nil {
			a.log.Error("http.readiness_failed", "error", err)
			writeError(w, http.StatusServiceUnavailable, "not_ready", "backend is unavailable")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("GET /metrics", a.metrics)
	a.mux = mux
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	// Generate locally; never trust arbitrary client header values in logs.
	id := strconv.FormatUint(a.sequence.Add(1), 10)
	w.Header().Set("X-Request-ID", id)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	rw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	var span trace.Span
	if r.Method == http.MethodPost && r.URL.Path == "/v1/jobs" {
		parent := a.propagator.Extract(r.Context(), propagation.HeaderCarrier(r.Header))
		ctx, admissionSpan := a.tracer.Start(parent, "small_chain.http.admission",
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(
				attribute.String("http.request.method", http.MethodPost),
				attribute.String("http.route", "/v1/jobs"),
				attribute.String("small_chain.storage", a.storage),
			),
		)
		span = admissionSpan
		r = r.WithContext(ctx)
		defer func() {
			span.SetAttributes(attribute.Int("http.response.status_code", rw.status))
			if rw.status >= 500 {
				span.SetStatus(codes.Error, "server error")
			}
			span.End()
		}()
	}
	a.mux.ServeHTTP(rw, r)
	a.requests.Add(1)
	if rw.status >= 500 {
		a.serverErrors.Add(1)
	}
	fields := []any{"request_id", id, "method", r.Method, "route", r.Pattern, "status", rw.status, "duration_ms", time.Since(start).Milliseconds()}
	if span != nil && span.SpanContext().IsValid() {
		fields = append(fields, "trace_id", span.SpanContext().TraceID().String(), "span_id", span.SpanContext().SpanID().String())
	}
	a.log.Info("http.request", fields...)
}

// StopAdmission is idempotent. Requests already inside Submit may finish; new
// requests receive 503 before a backend write begins.
func (a *API) StopAdmission() {
	if a.accepting.CompareAndSwap(true, false) {
		a.backend.StopAdmission()
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wrote {
		w.status = code
		w.wrote = true
		w.ResponseWriter.WriteHeader(code)
	}
}
func (w *statusWriter) Write(p []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

func (a *API) submit(w http.ResponseWriter, r *http.Request) {
	if !a.accepting.Load() {
		setAdmissionOutcome(r.Context(), "draining")
		writeError(w, http.StatusServiceUnavailable, "draining", jobs.ErrClosed.Error())
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var spec jobs.Spec
	if err := dec.Decode(&spec); err != nil {
		decodeError(r.Context(), w, err)
		return
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			err = errors.New("multiple JSON values")
		}
		decodeError(r.Context(), w, err)
		return
	}
	// Cancellation observed before admission must not create work. Once Submit
	// starts, its outcome may be committed; do not override a successful result.
	if err := r.Context().Err(); err != nil {
		outcome := "request_canceled"
		if errors.Is(err, context.DeadlineExceeded) {
			outcome = "request_timeout"
		}
		setAdmissionOutcome(r.Context(), outcome)
		writeError(w, http.StatusRequestTimeout, outcome, "request context ended before admission")
		return
	}
	j, replay, err := a.backend.Submit(r.Context(), r.Header.Get("Idempotency-Key"), spec)
	if err != nil {
		setAdmissionOutcome(r.Context(), admissionErrorOutcome(err))
		a.engineError(w, err)
		return
	}
	outcome := "accepted"
	if replay {
		outcome = "replayed"
	}
	trace.SpanFromContext(r.Context()).SetAttributes(
		attribute.String("small_chain.admission.outcome", outcome),
		attribute.Bool("small_chain.idempotency.replayed", replay),
		attribute.String("small_chain.job.id", j.ID),
	)
	w.Header().Set("Location", "/v1/jobs/"+j.ID)
	w.Header().Set("Idempotency-Replayed", strconv.FormatBool(replay))
	status := http.StatusAccepted
	if replay {
		status = http.StatusOK
	}
	writeJSON(w, status, j)
}

func setAdmissionOutcome(ctx context.Context, outcome string) {
	trace.SpanFromContext(ctx).SetAttributes(attribute.String("small_chain.admission.outcome", outcome))
}

func admissionErrorOutcome(err error) string {
	switch {
	case errors.Is(err, jobs.ErrInvalid):
		return "invalid_request"
	case errors.Is(err, jobs.ErrConflict), errors.Is(err, jobs.ErrTerminal):
		return "conflict"
	case errors.Is(err, jobs.ErrFull):
		return "queue_full"
	case errors.Is(err, jobs.ErrClosed):
		return "draining"
	case errors.Is(err, jobs.ErrCapacity):
		return "record_capacity"
	default:
		return "internal_error"
	}
}

func decodeError(ctx context.Context, w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		setAdmissionOutcome(ctx, "body_too_large")
		writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body exceeds 16 KiB")
		return
	}
	setAdmissionOutcome(ctx, "invalid_json")
	writeError(w, http.StatusBadRequest, "invalid_json", "expected one JSON object with known fields")
}

func (a *API) get(w http.ResponseWriter, r *http.Request) {
	j, err := a.backend.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		a.engineError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, j)
}

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	state := jobs.State(r.URL.Query().Get("state"))
	if !validJobListState(state) {
		writeError(w, http.StatusBadRequest, "invalid_request", "state must be queued, running, retrying, succeeded, failed, or canceled")
		return
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > postgres.MaxJobPageSize {
			writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("limit must be 1..%d", postgres.MaxJobPageSize))
			return
		}
		limit = parsed
	}
	before, err := decodeJobListCursor(r.URL.Query().Get("cursor"), state)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "cursor is invalid or does not match the state filter")
		return
	}
	page, err := a.backend.ListJobs(r.Context(), postgres.JobListOptions{State: state, Before: before, Limit: limit})
	if err != nil {
		a.engineError(w, err)
		return
	}
	response := jobListResponse{Jobs: page.Jobs}
	if page.Next != nil {
		response.NextCursor, err = encodeJobListCursor(*page.Next, state)
		if err != nil {
			a.log.Error("http.encode_job_cursor_failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *API) events(w http.ResponseWriter, r *http.Request) {
	afterID := int64(0)
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		parsed, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || parsed < 0 {
			writeError(w, http.StatusBadRequest, "invalid_request", "cursor must be a non-negative decimal event ID")
			return
		}
		afterID = parsed
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > postgres.MaxEventPageSize {
			writeError(w, http.StatusBadRequest, "invalid_request", fmt.Sprintf("limit must be 1..%d", postgres.MaxEventPageSize))
			return
		}
		limit = parsed
	}
	page, err := a.backend.ListEvents(r.Context(), r.PathValue("id"), afterID, limit)
	if err != nil {
		a.engineError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *API) cancel(w http.ResponseWriter, r *http.Request) {
	j, err := a.backend.Cancel(r.Context(), r.PathValue("id"))
	if err != nil {
		a.engineError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, j)
}

func (a *API) engineError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, jobs.ErrInvalid):
		writeError(w, 400, "invalid_request", err.Error())
	case errors.Is(err, jobs.ErrNotFound):
		writeError(w, 404, "not_found", err.Error())
	case errors.Is(err, jobs.ErrConflict), errors.Is(err, jobs.ErrTerminal):
		writeError(w, 409, "conflict", err.Error())
	case errors.Is(err, jobs.ErrFull):
		w.Header().Set("Retry-After", "1")
		writeError(w, 429, "queue_full", err.Error())
	case errors.Is(err, jobs.ErrClosed):
		writeError(w, 503, "draining", err.Error())
	case errors.Is(err, jobs.ErrCapacity):
		writeError(w, 503, "record_capacity", err.Error())
	case errors.Is(err, errEventHistoryUnavailable):
		writeError(w, http.StatusNotImplemented, "event_history_unavailable", err.Error())
	case errors.Is(err, errJobListUnavailable):
		writeError(w, http.StatusNotImplemented, "job_list_unavailable", err.Error())
	default:
		a.log.Error("http.internal_error", "error", err)
		writeError(w, 500, "internal_error", "internal error")
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func (a *API) metrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	metric := func(name, typ, help string, value any) {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n%s %v\n", name, help, name, typ, name, value)
	}
	fmt.Fprintln(w, "# HELP small_chain_backend_info Active storage backend.\n# TYPE small_chain_backend_info gauge")
	fmt.Fprintf(w, "small_chain_backend_info{storage=%q} 1\n", a.storage)
	metric("small_chain_http_requests_total", "counter", "Completed HTTP requests including probes.", a.requests.Load())
	metric("small_chain_http_server_errors_total", "counter", "HTTP responses with 5xx status.", a.serverErrors.Load())
	var (
		counts postgres.JobCounts
		stats  jobs.Stats
		err    error
	)
	if a.stats != nil {
		stats = a.stats()
		counts = postgres.JobCounts{
			jobs.Queued: int64(stats.States[jobs.Queued]), jobs.Running: int64(stats.States[jobs.Running]),
			jobs.Retrying: int64(stats.States[jobs.Retrying]), jobs.Succeeded: int64(stats.States[jobs.Succeeded]),
			jobs.Failed: int64(stats.States[jobs.Failed]), jobs.Canceled: int64(stats.States[jobs.Canceled]),
		}
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		counts, err = a.jobCounts(ctx)
	}
	if err != nil {
		a.log.Error("metrics.job_state_read_failed", "storage", a.storage, "error", err)
		metric("small_chain_job_state_metrics_up", "gauge", "Whether this scrape read authoritative job-state counts.", 0)
	} else {
		metric("small_chain_job_state_metrics_up", "gauge", "Whether this scrape read authoritative job-state counts.", 1)
		fmt.Fprintln(w, "# HELP small_chain_jobs Retained jobs by lifecycle state.\n# TYPE small_chain_jobs gauge")
		for _, state := range []jobs.State{jobs.Queued, jobs.Running, jobs.Retrying, jobs.Succeeded, jobs.Failed, jobs.Canceled} {
			fmt.Fprintf(w, "small_chain_jobs{state=%q} %d\n", state, counts[state])
		}
	}
	if a.stats == nil {
		return
	}
	s := stats
	metric("small_chain_queue_depth", "gauge", "Pending channel entries including canceled tombstones.", s.QueueDepth)
	metric("small_chain_workers", "gauge", "Configured worker slots, including slots occupied by retry backoff.", s.Workers)
	metric("small_chain_record_capacity", "gauge", "Maximum retained job records.", s.MaxJobs)
	metric("small_chain_attempts_total", "counter", "Started execution attempts.", s.Attempts)
	metric("small_chain_retries_total", "counter", "Scheduled retries.", s.Retries)
	metric("small_chain_rejections_total", "counter", "Admission rejections for queue, retention capacity or shutdown.", s.Rejected)
	fmt.Fprintln(w, "# HELP small_chain_attempt_duration_seconds Execution attempt duration, excluding backoff; no quantiles.\n# TYPE small_chain_attempt_duration_seconds summary")
	fmt.Fprintf(w, "small_chain_attempt_duration_seconds_sum %g\nsmall_chain_attempt_duration_seconds_count %d\n", s.DurationSeconds, s.Completed)
}
