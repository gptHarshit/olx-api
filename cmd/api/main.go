package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gptHarshit/olx-api/internal/config"
	"github.com/gptHarshit/olx-api/internal/db"
	"github.com/gptHarshit/olx-api/internal/handlers"
)

func main() {
	cfg := config.MustLoad()
	db, err := db.Connect(cfg.DatabaseUrl)
	if err != nil {
		log.Fatalf("main.database.connect %v", err)
	}

	fmt.Println("Database Connected Succesfully...")
	fmt.Println("Olx Server Started Running...")
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", handlers.Health)
	mux.HandleFunc("GET /listings", handlers.List(db))
	mux.HandleFunc("DELETE /listings/{id}", handlers.DeleteListing(db))

	srv := http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      mux,
		ReadTimeout:  time.Second * 10,
		WriteTimeout: time.Second * 30,
		IdleTimeout:  time.Second * 60,
	}
	log.Printf("Server is Running on the port %s", srv.Addr)

	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("Server Failed %v", err)
	}
}
