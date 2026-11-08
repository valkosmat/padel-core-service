package main

import (
	"log"

	"padel-core-service/db"
	"padel-core-service/internal/config"
)

func main() {
	cfg := config.Load()

	database, err := db.InitDB(cfg.DatabaseDSN)
	if err != nil {
		log.Fatalf("failed to run migrations: %v", err)
	}
	defer database.Close()

	log.Println("migrations applied")
}
