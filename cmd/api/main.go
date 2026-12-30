package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gptHarshit/olx-api/internal/config"
	"github.com/gptHarshit/olx-api/internal/db"
	"github.com/gptHarshit/olx-api/internal/handlers"
	"github.com/gptHarshit/olx-api/internal/middleware"
	"github.com/gptHarshit/olx-api/internal/storage"
	"github.com/gptHarshit/olx-api/internal/worker"
	"golang.org/x/time/rate"
)

const (
	serverShutdownTimeout = time.Second * 15
	workerShutdownTimeout = time.Second * 10
)

func main() {
	cfg := config.MustLoad()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := db.Connect(cfg.DatabaseUrl)
	if err != nil {
		log.Fatalf("main.database.connect %v", err)
	}

	logHandler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: true,
		Level:     slog.LevelInfo,
	})
	logger := slog.New(logHandler)

	slog.SetDefault(logger)

	fmt.Println("Database Connected Succesfully...")

	store, err := storage.NewR2(context.TODO(), &storage.R2Config{
		AccountID:    cfg.StorageAccountID,
		AccessKey:    cfg.StorageAccessKey,
		AccessSecret: cfg.StorageAccessSecret,
		Bucket:       cfg.StorageBucket,
	})

	if err != nil {
		log.Fatalf("main.Storage.r2 %v", err)
	}

	fmt.Println("Storage Initialised..")

	wrk := worker.New(db, store, logger)
	go wrk.Run(ctx)

	fmt.Println("Olx Server Started Running...")

	mux := http.NewServeMux()

	lh := handlers.NewListingHandler(db, logger, store)
	ah := handlers.NewAuthHandler(db, logger, cfg)
	uh := handlers.NewUploadHandler(logger, store)
	ch := handlers.NewCategoryHandler(db, logger)

	// rate.Every(time.Second*12) := 1 token will be filled in every 12 second
	// 60 sec / request per minutes
	// if request per minute allowed is 500 then 60/500 := 0.12
	globalLimiter := middleware.Ratelimit(logger, rate.Every(time.Second), 100)
	signinLimiter := middleware.Ratelimit(logger, rate.Every(time.Second*12), 5)
	signupLimiter := middleware.Ratelimit(logger, rate.Every(time.Minute), 3)
	contactLimiter := middleware.Ratelimit(logger, rate.Every(10*time.Second), 8)
	writeLimiter := middleware.Ratelimit(logger, rate.Every(5*time.Second), 12)
	requireAuth := middleware.RequireAuth(logger, cfg.JwtKey)
	requireAdmin := middleware.RequireAdmin(logger, db)

	mux.HandleFunc("GET /healthz", handlers.Health)
	mux.HandleFunc("GET /listings", lh.List)
	mux.Handle("DELETE /listings/{id}", requireAuth(http.HandlerFunc(lh.Delete)))
	mux.HandleFunc("GET /listings/{id}", lh.GetListingById)
	mux.Handle("POST /listings", requireAuth(http.HandlerFunc(lh.Create)))
	mux.Handle("PUT /listings/{id}", requireAuth(writeLimiter(http.HandlerFunc(lh.Update))))
	mux.Handle("POST /signup", signupLimiter(http.HandlerFunc(ah.Signup)))
	mux.Handle("POST /signin", signinLimiter(http.HandlerFunc(ah.Signin)))
	mux.Handle("GET /me", requireAuth(http.HandlerFunc(ah.UserData)))
	mux.Handle("POST /uploads/presign", requireAuth(http.HandlerFunc(uh.Presign)))
	mux.Handle("GET /listings/{id}/contact", requireAuth(contactLimiter(http.HandlerFunc(lh.ContactSeller))))
	mux.Handle("POST /categories", requireAuth(requireAdmin(http.HandlerFunc(ch.Add))))
	mux.HandleFunc("GET /categories", ch.Get)
	mux.HandleFunc("GET /categories/{id}", ch.GetById)
	mux.Handle("PUT /categories/{id}", requireAuth(requireAdmin(http.HandlerFunc(ch.Update))))
	mux.Handle("DELETE /categories/{id}", requireAuth(requireAdmin(http.HandlerFunc(ch.Delete))))
	mux.Handle("GET /me/listings", requireAuth(http.HandlerFunc(lh.MyListing)))
	mux.Handle("GET /me/listings/{id}", requireAuth(http.HandlerFunc(lh.GetMyListingById)))

	handler := globalLimiter(middleware.RequestID(mux))

	srv := http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      handler,
		ReadTimeout:  time.Second * 10,
		WriteTimeout: time.Second * 30,
		IdleTimeout:  time.Second * 60,
	}

	go func() {
		log.Printf("Server is Running on the port %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Server Failed %v", err)
		}
	}()

	log.Printf("After server block, block :- server ke dabbe ke baad")

	<-ctx.Done()
	stop()

	srvShutDownCtx, cancel := context.WithTimeout(context.Background(), serverShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(srvShutDownCtx); err != nil {
		logger.Error("server shutdown failed", "err", err)
	}

	select {
	case <-wrk.Done():
	case <-time.After(workerShutdownTimeout):
		logger.Warn("worker still busy , exist anyway")
	}

	db.Close()
	logger.Info("bye")

}
