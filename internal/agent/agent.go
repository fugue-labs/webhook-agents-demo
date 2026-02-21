// Package agent provides webhook processing using gollem with CodeMode (monty-go).
// The agent receives webhook payloads and tenant-defined rules, then generates
// Python code to parse, apply business logic, and return actions — all sandboxed in WASM.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	montygo "github.com/fugue-labs/monty-go"

	"github.com/fugue-labs/gollem/core"
	"github.com/fugue-labs/gollem/ext/monty"
)

// WebhookAgent processes webhook payloads using LLM-generated Python code.
type WebhookAgent struct {
	model  core.Model
	runner *montygo.Runner
}

// ProcessResult contains the agent's response after processing a webhook.
type ProcessResult struct {
	Actions []Action `json:"actions"`
	Summary string   `json:"summary"`
}

// Action represents a single action the agent decided to take.
type Action struct {
	Type    string         `json:"type"`
	Details map[string]any `json:"details"`
}

// New creates a new WebhookAgent backed by the given LLM provider.
func New(model core.Model) (*WebhookAgent, error) {
	runner, err := montygo.New()
	if err != nil {
		return nil, fmt.Errorf("create monty runner: %w", err)
	}
	return &WebhookAgent{
		model:  model,
		runner: runner,
	}, nil
}

// Close releases WASM resources.
func (wa *WebhookAgent) Close() error {
	return wa.runner.Close()
}

// Process handles a webhook payload according to tenant-defined rules.
func (wa *WebhookAgent) Process(ctx context.Context, source string, payload json.RawMessage, rules json.RawMessage) (*ProcessResult, error) {
	// Define tools available to the agent's Python code.
	tools := []core.Tool{
		core.FuncTool[logActionParams](
			"log_action",
			"Log an action to take in response to the webhook event",
			func(ctx context.Context, p logActionParams) (string, error) {
				return fmt.Sprintf("logged action: %s", p.ActionType), nil
			},
		),
		core.FuncTool[sendNotificationParams](
			"send_notification",
			"Send a notification about the webhook event",
			func(ctx context.Context, p sendNotificationParams) (string, error) {
				return fmt.Sprintf("notification sent to %s: %s", p.Channel, p.Message), nil
			},
		),
		core.FuncTool[lookupParams](
			"lookup_data",
			"Look up related data by key",
			func(ctx context.Context, p lookupParams) (string, error) {
				return fmt.Sprintf(`{"key": %q, "found": true}`, p.Key), nil
			},
		),
	}

	// Wrap tools with CodeMode for Python execution.
	cm := monty.New(wa.runner, tools,
		monty.WithLimits(montygo.Limits{
			MaxMemoryBytes: 64 * 1024 * 1024, // 64MB
		}),
	)

	// Build the prompt with webhook context.
	prompt := fmt.Sprintf(
		"Process this %s webhook event.\n\nPayload:\n%s\n\nTenant rules:\n%s\n\n"+
			"Analyze the payload according to the tenant rules. Use the available functions "+
			"to take appropriate actions. Return a JSON object with 'actions' (list of actions taken) "+
			"and 'summary' (brief description of what happened).",
		source, string(payload), string(rules),
	)

	systemPrompt := "You are a webhook processing agent. You receive webhook payloads and tenant-defined " +
		"rules, then write Python code to analyze the payload and take actions using the available functions. " +
		"Always respond with valid JSON containing 'actions' and 'summary' fields.\n\n" +
		cm.SystemPrompt()

	// Create and run the agent.
	agent := core.NewAgent[ProcessResult](
		wa.model,
		core.WithSystemPrompt[ProcessResult](systemPrompt),
		core.WithTools[ProcessResult](cm.Tool()),
		core.WithMaxRetries[ProcessResult](2),
	)

	result, err := agent.Run(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("agent run: %w", err)
	}

	log.Printf("webhook processed: source=%s actions=%d tokens=%d",
		source, len(result.Output.Actions), result.Usage.TotalTokens())

	return &result.Output, nil
}

type logActionParams struct {
	ActionType string `json:"action_type" jsonschema:"description=The type of action to log"`
	Details    string `json:"details" jsonschema:"description=Details about the action"`
}

type sendNotificationParams struct {
	Channel string `json:"channel" jsonschema:"description=Notification channel (email, slack, webhook)"`
	Message string `json:"message" jsonschema:"description=The notification message"`
}

type lookupParams struct {
	Key string `json:"key" jsonschema:"description=The key to look up"`
}
