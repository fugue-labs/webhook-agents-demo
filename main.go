// webhook-agents-demo demonstrates how gollem + monty-go can handle
// Stripe/GitHub/Shopify webhooks with LLM-generated Python orchestration,
// all in a single Go binary.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/fugue-labs/gollem/provider/openai"
	"github.com/fugue-labs/webhook-agents-demo/internal/server"
	"github.com/fugue-labs/webhook-agents-demo/internal/store"
)

func main() {
	port := flag.Int("port", 8080, "HTTP server port")
	provider := flag.String("provider", "ollama", "LLM provider: ollama, openai, litellm")
	model := flag.String("model", "llama3", "Model name")
	dbPath := flag.String("db", "webhooks.db", "SQLite database path")
	litellmURL := flag.String("litellm-url", "http://localhost:4000", "LiteLLM proxy URL")
	flag.Parse()

	// Create LLM provider.
	var llm *openai.Provider
	switch *provider {
	case "ollama":
		llm = openai.NewOllama(openai.WithModel(*model))
	case "openai":
		llm = openai.New(openai.WithModel(*model))
	case "litellm":
		llm = openai.NewLiteLLM(*litellmURL, openai.WithModel(*model))
	default:
		log.Fatalf("unknown provider: %s (use ollama, openai, or litellm)", *provider)
	}

	// Initialize SQLite store.
	db, err := store.New(*dbPath)
	if err != nil {
		log.Fatalf("failed to initialize database: %v", err)
	}
	defer db.Close()

	// Create and start HTTP server.
	srv := server.New(llm, db, fmt.Sprintf(":%d", *port))

	// Graceful shutdown on SIGINT/SIGTERM.
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("webhook-agents-demo listening on :%d (provider=%s, model=%s)", *port, *provider, *model)
		if err := srv.ListenAndServe(); err != nil {
			log.Printf("server stopped: %v", err)
		}
	}()

	<-done
	log.Println("shutting down...")
}
