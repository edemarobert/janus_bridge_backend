package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/janus-bridge/janus-gateway/internal/adapters"
	"github.com/janus-bridge/janus-gateway/internal/auth"
	"github.com/janus-bridge/janus-gateway/internal/cache"
	"github.com/janus-bridge/janus-gateway/internal/circuitbreaker"
	"github.com/janus-bridge/janus-gateway/internal/database"
	"github.com/janus-bridge/janus-gateway/internal/gateway"
	"github.com/janus-bridge/janus-gateway/internal/observability"
	"github.com/janus-bridge/janus-gateway/internal/sanitizer"
	"github.com/janus-bridge/janus-gateway/internal/translator"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	// Command line flags
	port := flag.String("port", "8080", "Server port")
	redisAddr := flag.String("redis", "localhost:6379", "Redis address")
	jwtSecret := flag.String("jwt-secret", "your-secret-key", "JWT signing secret")
	jwtIssuer := flag.String("jwt-issuer", "janus-bridge", "JWT issuer")
	mainframeHost := flag.String("mainframe-host", "localhost", "Mainframe host")
	mainframePort := flag.Int("mainframe-port", 20000, "Mainframe port")

	// Database flags
	dbHost := flag.String("db-host", "localhost", "PostgreSQL host")
	dbPort := flag.Int("db-port", 5432, "PostgreSQL port")
	dbUser := flag.String("db-user", "postgres", "PostgreSQL user")
	dbPassword := flag.String("db-password", "postgres", "PostgreSQL password")
	dbName := flag.String("db-name", "janus_bridge", "PostgreSQL database name")

	flag.Parse()

	log.Println("Starting Janus Bridge Gateway...")

	// Initialize observability
	tp, err := observability.InitTracer("janus-gateway")
	if err != nil {
		log.Fatalf("Failed to initialize tracer: %v", err)
	}
	defer tp.Shutdown(context.Background())

	// metrics := observability.NewMetrics()
	log.Println("✓ Observability initialized")

	// Initialize cache
	cacheManager, err := cache.NewCacheManager(*redisAddr, 5*time.Minute)
	if err != nil {
		log.Fatalf("Failed to initialize cache: %v", err)
	}
	defer cacheManager.Close()
	log.Println("✓ Cache initialized")

	// Initialize database
	dbConfig := database.Config{
		Host:     *dbHost,
		Port:     *dbPort,
		User:     *dbUser,
		Password: *dbPassword,
		DBName:   *dbName,
		SSLMode:  "disable",
	}
	db, err := database.NewDatabase(dbConfig)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	// Initialize database schema
	if err := db.InitSchema(); err != nil {
		log.Fatalf("Failed to initialize database schema: %v", err)
	}
	log.Println("✓ Database initialized")

	// Initialize adapters
	registry := adapters.NewAdapterRegistry()
	mainframeAdapter := adapters.NewMainframeAdapter(*mainframeHost, *mainframePort, 5*time.Second)
	sqlAdapter := adapters.NewSQLAdapter("oracle", "user/pass@localhost:1521/orcl", 5*time.Second)
	terminalAdapter := adapters.NewTerminalAdapter("localhost", 3270, 5*time.Second)

	registry.Register("mainframe", mainframeAdapter)
	registry.Register("cobol", mainframeAdapter)
	registry.Register("sql", sqlAdapter)
	registry.Register("oracle", sqlAdapter)
	registry.Register("terminal", terminalAdapter)

	log.Println("✓ Adapters registered")

	// Initialize core components
	tokenValidator := auth.NewTokenValidator(*jwtSecret, *jwtIssuer)
	throttler := gateway.NewAdaptiveThrottler(100, 50) // 100 RPS, max 50 in-flight
	trans := translator.NewTranslator()
	sanitize := sanitizer.NewResponseSanitizer()
	breaker := circuitbreaker.NewCircuitBreaker(5, 30*time.Second, 5*time.Second)

	log.Println("✓ Core components initialized")

	// Create handler
	handler := gateway.NewHandler(tokenValidator, throttler, cacheManager, registry, trans, sanitize, breaker, db)

	// Setup routes
	mux := http.NewServeMux()
	mux.HandleFunc("/api/execute", handler.ExecuteRequest)
	mux.HandleFunc("/health", handler.HealthCheck)
	mux.Handle("/metrics", promhttp.Handler())

	log.Println("✓ Routes configured")

	// Start server
	server := &http.Server{
		Addr:         ":" + *port,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("Starting server on %s\n", server.Addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server error: %v", err)
	}
}
