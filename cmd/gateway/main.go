package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"k8s-ai-gateway/internal/api"
	"k8s-ai-gateway/internal/approval"
	"k8s-ai-gateway/internal/audit"
	"k8s-ai-gateway/internal/deploy"
	"k8s-ai-gateway/internal/policy"
	"k8s-ai-gateway/internal/tracing"
)

func main() {
	ctx := context.Background()

	// tracing
	otlpEndpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	shutdown, err := tracing.Init(ctx, "k8s-ai-gateway", otlpEndpoint)
	if err != nil {
		log.Fatalf("tracing init: %v", err)
	}
	defer func() { _ = shutdown(ctx) }()

	// policy
	policyPath := envOr("POLICY_FILE", "configs/policy.yaml")
	engine, err := policy.Load(policyPath)
	if err != nil {
		log.Fatalf("load policy %s: %v", policyPath, err)
	}
	log.Printf("policy loaded from %s", policyPath)

	// services
	approvalStore := approval.NewStore(30 * time.Minute)
	auditLog := audit.New(os.Stdout)
	controller := deploy.New(envOr("K8S_NAMESPACE", "default"))

	// routes
	mux := http.NewServeMux()
	h := api.New(engine, approvalStore, auditLog, controller)
	h.Register(mux)

	addr := ":" + envOr("PORT", "8080")
	srv := &http.Server{
		Addr:         addr,
		Handler:      requestLogger(mux),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stop
		log.Println("shutting down...")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	log.Printf("k8s-ai-gateway listening on %s", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &responseWriter{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(rw, r)
		fmt.Printf("%s %s %d %v\n", r.Method, r.URL.Path, rw.code, time.Since(start).Round(time.Microsecond))
	})
}

type responseWriter struct {
	http.ResponseWriter
	code int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.code = code
	rw.ResponseWriter.WriteHeader(code)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
