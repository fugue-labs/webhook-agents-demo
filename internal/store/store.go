// Package store provides SQLite-based storage for tenants and webhook events.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// Store manages tenant and event persistence via SQLite.
type Store struct {
	db *sql.DB
}

// Tenant represents a registered webhook consumer.
type Tenant struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	WebhookRules json.RawMessage `json:"webhook_rules"`
	CreatedAt    time.Time       `json:"created_at"`
}

// Event represents a processed webhook event.
type Event struct {
	ID        string          `json:"id"`
	TenantID  string          `json:"tenant_id"`
	Source    string          `json:"source"`
	Payload   json.RawMessage `json:"payload"`
	Result    json.RawMessage `json:"result"`
	CreatedAt time.Time       `json:"created_at"`
}

// New creates a new Store backed by the given SQLite database path.
func New(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// Close closes the database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS tenants (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			webhook_rules TEXT NOT NULL DEFAULT '{}',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE IF NOT EXISTS events (
			id TEXT PRIMARY KEY,
			tenant_id TEXT NOT NULL,
			source TEXT NOT NULL,
			payload TEXT NOT NULL DEFAULT '{}',
			result TEXT NOT NULL DEFAULT '{}',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (tenant_id) REFERENCES tenants(id)
		);
	`)
	return err
}

// CreateTenant inserts a new tenant.
func (s *Store) CreateTenant(t Tenant) error {
	_, err := s.db.Exec(
		`INSERT INTO tenants (id, name, webhook_rules, created_at) VALUES (?, ?, ?, ?)`,
		t.ID, t.Name, string(t.WebhookRules), t.CreatedAt,
	)
	return err
}

// GetTenant retrieves a tenant by ID.
func (s *Store) GetTenant(id string) (*Tenant, error) {
	row := s.db.QueryRow(`SELECT id, name, webhook_rules, created_at FROM tenants WHERE id = ?`, id)
	var t Tenant
	var rules string
	if err := row.Scan(&t.ID, &t.Name, &rules, &t.CreatedAt); err != nil {
		return nil, err
	}
	t.WebhookRules = json.RawMessage(rules)
	return &t, nil
}

// ListTenants returns all tenants.
func (s *Store) ListTenants() ([]Tenant, error) {
	rows, err := s.db.Query(`SELECT id, name, webhook_rules, created_at FROM tenants ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tenants []Tenant
	for rows.Next() {
		var t Tenant
		var rules string
		if err := rows.Scan(&t.ID, &t.Name, &rules, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.WebhookRules = json.RawMessage(rules)
		tenants = append(tenants, t)
	}
	return tenants, rows.Err()
}

// CreateEvent inserts a new event.
func (s *Store) CreateEvent(e Event) error {
	_, err := s.db.Exec(
		`INSERT INTO events (id, tenant_id, source, payload, result, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		e.ID, e.TenantID, e.Source, string(e.Payload), string(e.Result), e.CreatedAt,
	)
	return err
}

// ListEvents returns recent events, optionally filtered by tenant.
func (s *Store) ListEvents(tenantID string, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows *sql.Rows
	var err error
	if tenantID != "" {
		rows, err = s.db.Query(
			`SELECT id, tenant_id, source, payload, result, created_at FROM events WHERE tenant_id = ? ORDER BY created_at DESC LIMIT ?`,
			tenantID, limit,
		)
	} else {
		rows, err = s.db.Query(
			`SELECT id, tenant_id, source, payload, result, created_at FROM events ORDER BY created_at DESC LIMIT ?`,
			limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []Event
	for rows.Next() {
		var e Event
		var payload, result string
		if err := rows.Scan(&e.ID, &e.TenantID, &e.Source, &payload, &result, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Payload = json.RawMessage(payload)
		e.Result = json.RawMessage(result)
		events = append(events, e)
	}
	return events, rows.Err()
}
