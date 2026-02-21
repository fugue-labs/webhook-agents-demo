// Package server provides the HTTP server with webhook and management endpoints.
package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/fugue-labs/gollem/core"
	"github.com/fugue-labs/webhook-agents-demo/internal/agent"
	"github.com/fugue-labs/webhook-agents-demo/internal/store"
)

// Server handles webhook HTTP requests and tenant management.
type Server struct {
	agent *agent.WebhookAgent
	store *store.Store
	http  *http.Server
}

// New creates a new Server with the given LLM model, store, and listen address.
func New(model core.Model, db *store.Store, addr string) *Server {
	wa, err := agent.New(model)
	if err != nil {
		log.Fatalf("failed to create webhook agent: %v", err)
	}

	s := &Server{
		agent: wa,
		store: db,
	}

	mux := http.NewServeMux()

	// Webhook endpoints.
	mux.HandleFunc("POST /webhooks/stripe", s.handleStripeWebhook)
	mux.HandleFunc("POST /webhooks/github", s.handleGitHubWebhook)
	mux.HandleFunc("POST /webhooks/shopify", s.handleShopifyWebhook)

	// Tenant management.
	mux.HandleFunc("GET /tenants", s.handleListTenants)
	mux.HandleFunc("POST /tenants", s.handleCreateTenant)

	// Event listing.
	mux.HandleFunc("GET /events", s.handleListEvents)

	s.http = &http.Server{
		Addr:    addr,
		Handler: mux,
	}
	return s
}

// ListenAndServe starts the HTTP server.
func (s *Server) ListenAndServe() error {
	return s.http.ListenAndServe()
}

func (s *Server) handleStripeWebhook(w http.ResponseWriter, r *http.Request) {
	s.processWebhook(w, r, "stripe")
}

func (s *Server) handleGitHubWebhook(w http.ResponseWriter, r *http.Request) {
	s.processWebhook(w, r, "github")
}

func (s *Server) handleShopifyWebhook(w http.ResponseWriter, r *http.Request) {
	s.processWebhook(w, r, "shopify")
}

func (s *Server) processWebhook(w http.ResponseWriter, r *http.Request, source string) {
	tenantID := r.Header.Get("X-Tenant-ID")
	if tenantID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "X-Tenant-ID header required"})
		return
	}

	tenant, err := s.store.GetTenant(tenantID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "tenant not found"})
		return
	}

	var payload json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}

	result, err := s.agent.Process(r.Context(), source, payload, tenant.WebhookRules)
	if err != nil {
		log.Printf("agent processing error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "processing failed"})
		return
	}

	resultJSON, _ := json.Marshal(result)
	event := store.Event{
		ID:        newID(),
		TenantID:  tenantID,
		Source:    source,
		Payload:   payload,
		Result:    resultJSON,
		CreatedAt: time.Now(),
	}
	if err := s.store.CreateEvent(event); err != nil {
		log.Printf("failed to store event: %v", err)
	}

	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleListTenants(w http.ResponseWriter, r *http.Request) {
	tenants, err := s.store.ListTenants()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, tenants)
}

func (s *Server) handleCreateTenant(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name         string          `json:"name"`
		WebhookRules json.RawMessage `json:"webhook_rules"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
		return
	}
	if req.WebhookRules == nil {
		req.WebhookRules = json.RawMessage(`{}`)
	}

	tenant := store.Tenant{
		ID:           newID(),
		Name:         req.Name,
		WebhookRules: req.WebhookRules,
		CreatedAt:    time.Now(),
	}
	if err := s.store.CreateTenant(tenant); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, tenant)
}

func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	tenantID := r.URL.Query().Get("tenant_id")
	events, err := s.store.ListEvents(tenantID, 50)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}
