package api

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/keitahigaki/tfdrift-falco/pkg/api/broadcaster"
	"github.com/keitahigaki/tfdrift-falco/pkg/api/handlers"
	apimiddleware "github.com/keitahigaki/tfdrift-falco/pkg/api/middleware"
	"github.com/keitahigaki/tfdrift-falco/pkg/api/sse"
	"github.com/keitahigaki/tfdrift-falco/pkg/api/websocket"
	"github.com/keitahigaki/tfdrift-falco/pkg/config"
	"github.com/keitahigaki/tfdrift-falco/pkg/detector"
	"github.com/keitahigaki/tfdrift-falco/pkg/graph"
	"github.com/keitahigaki/tfdrift-falco/pkg/rbac"
	"github.com/keitahigaki/tfdrift-falco/pkg/terraform"
	log "github.com/sirupsen/logrus"
)

// Server represents the API server
type Server struct {
	cfg          *config.Config
	detector     *detector.Detector
	broadcaster  *broadcaster.Broadcaster
	graphStore   *graph.Store
	stateManager *terraform.StateManager
	wsHandler    *websocket.Handler
	sseHandler   *sse.Handler
	router       *chi.Mux
	port         int
	version      string
}

// NewServer creates a new API server
func NewServer(cfg *config.Config, det *detector.Detector, port int, version string) *Server {
	// Create broadcaster
	bc := broadcaster.NewBroadcaster()

	// Create WebSocket handler
	wsHandler := websocket.NewHandler(bc)

	// Create SSE handler
	sseHandler := sse.NewHandler(bc)

	s := &Server{
		cfg:          cfg,
		detector:     det,
		broadcaster:  bc,
		graphStore:   graph.NewStore(),
		stateManager: det.GetStateManager(),
		wsHandler:    wsHandler,
		sseHandler:   sseHandler,
		port:         port,
		version:      version,
	}

	s.setupRouter()

	// Connect detector to broadcaster and graph store
	det.SetBroadcaster(bc)
	det.SetGraphStore(s.graphStore)
	log.Info("Connected detector to broadcaster and graph store")

	// Connect StateManager to GraphStore for Terraform State-based graph building
	if s.stateManager != nil {
		s.graphStore.SetStateManager(s.stateManager)
		log.Info("Connected Terraform StateManager to GraphStore")
	}

	// Note: Graph will be populated automatically with Terraform State resources
	// and drift events will be overlaid as they are detected

	return s
}

// setupRouter configures all routes and middleware
func (s *Server) setupRouter() {
	r := chi.NewRouter()

	// Middleware
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(apimiddleware.OTelHTTP("tfdrift-falco-api"))
	r.Use(apimiddleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(apimiddleware.NewCORS().Handler)

	// Security middleware
	r.Use(apimiddleware.SecurityHeaders)
	r.Use(apimiddleware.InputValidation(apimiddleware.DefaultValidationConfig()))
	r.Use(apimiddleware.RateLimit(apimiddleware.DefaultRateLimitConfig()))

	// Health check (no /api/v1 prefix for simplicity)
	healthHandler := handlers.NewHealthHandlerWithReadiness(s.version, s.detector.FalcoReadiness)
	r.Get("/health", healthHandler.GetHealth)

	// API v1 routes
	r.Route("/api/v1", func(r chi.Router) {
		// Health check also available under /api/v1
		r.Get("/health", healthHandler.GetHealth)

		// SSE endpoint (Phase 4) - no timeout middleware for streaming
		r.Get("/stream", s.sseHandler.HandleSSE)

		// Falco HTTP-output receiver (ADR-006). Only mounted when the Falco
		// transport is "http"; Falco POSTs one JSON alert per request here.
		// Auth/source-restriction for this ingress is folded into the API-wide
		// auth work (#341); until then the API binds to localhost only (#328).
		if s.detector != nil && s.detector.UsesHTTPFalcoTransport() {
			r.Post("/falco/events", s.detector.FalcoHTTPHandler())
		}

		// Regular API routes with timeout
		r.Group(func(r chi.Router) {
			// Timeout for non-streaming API routes
			r.Use(middleware.Timeout(60 * time.Second))

			// Graph endpoints (read-only, requires Viewer role)
			r.Group(func(r chi.Router) {
				r.Use(apimiddleware.RequireRole(rbac.RoleViewer))
				graphHandler := handlers.NewGraphHandler(s.graphStore)
				r.Get("/graph", graphHandler.GetGraph)
				r.Get("/graph/nodes", graphHandler.GetNodes)
				r.Get("/graph/edges", graphHandler.GetEdges)

				// Graph Query endpoints (Neo4j-style, read-only)
				graphQueryHandler := handlers.NewGraphQueryHandler(s.graphStore)
				r.Get("/graph/nodes/{id}", graphQueryHandler.GetNode)
				r.Get("/graph/path", graphQueryHandler.GetPath)
				r.Get("/graph/impact/{id}", graphQueryHandler.GetImpactRadius)
				r.Get("/graph/dependencies/{id}", graphQueryHandler.GetDependencies)
				r.Get("/graph/dependents/{id}", graphQueryHandler.GetDependents)
				r.Get("/graph/critical", graphQueryHandler.GetCriticalNodes)
				r.Get("/graph/neighbors/{id}", graphQueryHandler.GetNeighbors)
				r.Get("/graph/relationships/{id}", graphQueryHandler.GetRelationships)
				r.Get("/graph/stats", graphQueryHandler.GetGraphStats)

				// State endpoints (read-only)
				stateHandler := handlers.NewStateHandler(s.stateManager)
				r.Get("/state", stateHandler.GetState)
				r.Get("/state/resources", stateHandler.GetResources)
				r.Get("/state/resource/{id}", stateHandler.GetResource)

				// Events endpoints (read-only)
				eventsHandler := handlers.NewEventsHandler(s.graphStore)
				r.Get("/events", eventsHandler.GetEvents)
				r.Get("/events/{id}", eventsHandler.GetEvent)

				// Drifts endpoints (read-only)
				driftsHandler := handlers.NewDriftsHandler(s.graphStore)
				r.Get("/drifts", driftsHandler.GetDrifts)
				r.Get("/drifts/{id}", driftsHandler.GetDrift)

				// Stats endpoints (read-only)
				statsHandler := handlers.NewStatsHandler(s.graphStore)
				r.Get("/stats", statsHandler.GetStats)

				// Discovery endpoints (read-only, requires Viewer)
				discoveryHandler := handlers.NewDiscoveryHandler(s.stateManager)
				r.Get("/discovery/scan", discoveryHandler.DiscoverAWSResources)
				r.Get("/discovery/drift", discoveryHandler.DetectDrift)
				r.Get("/discovery/drift/summary", discoveryHandler.GetDriftSummary)

				// Provider status endpoints (read-only, requires Viewer)
				providerStatusHandler := handlers.NewProviderStatusHandler(s.detector.GetProviderRegistry())
				r.Get("/providers", providerStatusHandler.GetProviderStatus)
				r.Get("/providers/status", providerStatusHandler.GetProviderStatus)
				r.Get("/providers/summary", providerStatusHandler.GetProviderSummary)
			})

			// Graph match endpoint requires Editor role
			r.Group(func(r chi.Router) {
				r.Use(apimiddleware.RequireRole(rbac.RoleEditor))
				graphQueryHandler := handlers.NewGraphQueryHandler(s.graphStore)
				r.Post("/graph/match", graphQueryHandler.MatchPattern)
			})
		})
	})

	// WebSocket endpoint (Phase 3)
	r.Get("/ws", s.wsHandler.HandleWebSocket)

	s.router = r
}

// Start starts the API server
func (s *Server) Start(ctx context.Context) error {
	addr := fmt.Sprintf(":%d", s.port)
	server := &http.Server{
		Addr:         addr,
		Handler:      s.router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Infof("Starting API server on %s", addr)
	log.Infof("Health check: http://localhost%s/health", addr)
	log.Infof("API base URL: http://localhost%s/api/v1", addr)
	log.Infof("WebSocket URL: ws://localhost%s/ws", addr)
	log.Infof("SSE Stream URL: http://localhost%s/api/v1/stream", addr)

	// Bind first so a port conflict returns an error to the caller
	// instead of terminating the process from a goroutine.
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("API server listen on %s: %w", addr, err)
	}

	errCh := make(chan error, 1)
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	// Wait for context cancellation or a serve failure
	select {
	case err := <-errCh:
		return fmt.Errorf("API server error: %w", err)
	case <-ctx.Done():
	}
	log.Info("Shutting down API server...")

	// Graceful shutdown with timeout
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Errorf("API server shutdown error: %v", err)
		return err
	}

	log.Info("API server stopped")
	return nil
}

// GetBroadcaster returns the broadcaster for detector integration
func (s *Server) GetBroadcaster() *broadcaster.Broadcaster {
	return s.broadcaster
}

// GetGraphStore returns the graph store for detector integration
func (s *Server) GetGraphStore() *graph.Store {
	return s.graphStore
}
