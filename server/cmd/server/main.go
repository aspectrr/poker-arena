package main

import (
	"log"

	"pokerarena/internal/api"
	"pokerarena/internal/arena"
	"pokerarena/internal/config"
	"pokerarena/internal/llm"
	"pokerarena/internal/storage"
)

func main() {
	cfg := config.FromEnv()

	db, err := storage.OpenPostgres()
	if err != nil {
		log.Fatalf("failed to connect database: %v", err)
	}

	llmClient, err := llm.NewClient()
	if err != nil {
		log.Fatalf("failed to initialize OpenRouter client: %v", err)
	}

	pokerArena := arena.New(db, llmClient)
	router := api.NewRouter(pokerArena)

	if err := router.Run(":" + cfg.Port); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
