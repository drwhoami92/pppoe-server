package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"isp-billing/internal/api"
	"isp-billing/internal/config"
	"isp-billing/internal/pppoe"
	"isp-billing/internal/radius"
	"isp-billing/internal/repository"
	"isp-billing/internal/service"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Println("╔══════════════════════════════════════════╗")
	log.Println("║   BRASOS — Carrier-Grade Control Plane   ║")
	log.Println("╚══════════════════════════════════════════╝")

	// 1. Load config
	cfg := config.Load()

	// 2. Init datastores
	db := repository.NewPostgresDB(cfg.DBConnStr)
	cache := repository.NewRedisCache(cfg.RedisAddr)

	// 3. Init Repositories
	userRepo := repository.NewUserRepository(db)
	sessionRepo := repository.NewSessionRepository(db)
	profileRepo := repository.NewProfileRepository(db)
	logRepo := repository.NewLogRepository(db)
	ipPoolRepo := repository.NewIPPoolRepository(db)
	invoiceRepo := repository.NewInvoiceRepository(db)
	adminRepo := repository.NewAdminUserRepository(db)

	// 4. Init accel-ppp, shaper, event engine
	accelSvc := pppoe.NewAccelPPPQueue()
	shaperSvc := pppoe.NewTcShaper()
	eventEngine := pppoe.NewRedisEventEngine(cache)

	// 5. Init business logic
	billingSvc := service.NewBillingService(
		userRepo, sessionRepo, profileRepo, logRepo, ipPoolRepo, invoiceRepo,
		adminRepo, db, accelSvc, shaperSvc, eventEngine, cache,
	)

	// 6. Init HTTP/WS
	hub := api.NewHub(billingSvc)
	api.StartHub(hub)

	router := api.SetupRouter(billingSvc)

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// 7. Start AAA (RADIUS)
	radiusSvc := radius.NewRadiusServer(billingSvc, 1812, "brasos_secret")
	radiusSvc.Start()

	// 8. Start background workers
	go pppoe.StartLogWatcher(billingSvc)
	go billingSvc.StartBillingWorker(1 * time.Hour)
	go billingSvc.StartStatsCollector()

	// 9. Start HTTP server
	go func() {
		log.Printf("Control Plane listening on :%s", cfg.Port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %s\n", err)
		}
	}()

	// 10. Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down gracefully...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Fatal("Server forced to shutdown:", err)
	}
	db.Pool.Close()
	log.Println("Server exited cleanly.")
}
