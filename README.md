# webhook-agents-demo

Multi-tenant webhook processing with LLM-generated Python orchestration, all in a single Go binary.

This demo shows how [gollem](https://github.com/fugue-labs/gollem) + [monty-go](https://github.com/fugue-labs/monty-go) can handle Stripe, GitHub, and Shopify webhooks using an AI agent that writes and executes Python code in a WASM sandbox.

## What This Demonstrates

- **CodeMode**: The LLM writes Python code to process webhooks instead of just returning JSON. This enables complex multi-step logic, data transformations, and conditional flows.
- **WASM Sandboxing**: All Python execution runs inside a WebAssembly sandbox via monty-go. No system access, no network calls, no file I/O — just pure computation.
- **Multi-Tenant Isolation**: Each tenant defines their own webhook processing rules. The agent applies tenant-specific logic without cross-contamination.
- **Single Binary**: No Docker, no Python runtime, no external dependencies. One `go build` produces everything you need.

## Architecture

```
                    ┌─────────────────────────────────────┐
                    │           HTTP Server                │
                    │  POST /webhooks/stripe               │
                    │  POST /webhooks/github               │
                    │  POST /webhooks/shopify              │
                    └──────────────┬──────────────────────┘
                                   │
                    ┌──────────────▼──────────────────────┐
                    │         Webhook Agent                │
                    │                                      │
                    │  1. Receives payload + tenant rules   │
                    │  2. LLM generates Python code        │
                    │  3. Python runs in WASM sandbox      │
                    │  4. Python calls Go tools via FFI     │
                    │  5. Returns structured actions        │
                    └──────────────┬──────────────────────┘
                                   │
              ┌────────────────────┼────────────────────┐
              │                    │                     │
     ┌────────▼────────┐ ┌────────▼────────┐  ┌────────▼────────┐
     │   log_action    │ │send_notification│  │  lookup_data    │
     │   (Go tool)     │ │   (Go tool)     │  │   (Go tool)     │
     └─────────────────┘ └─────────────────┘  └─────────────────┘
```

## How CodeMode Works

Instead of asking the LLM to return a fixed JSON response, CodeMode gives the LLM a Python execution environment with access to Go-defined tools as Python functions:

```python
# The LLM writes code like this:
payload = {"type": "invoice.paid", "amount": 5000}

if payload["type"] == "invoice.paid" and payload["amount"] > 1000:
    send_notification(
        channel="slack",
        message=f"Large invoice paid: ${payload['amount']/100:.2f}"
    )
    log_action(action_type="large_payment", details=f"Amount: {payload['amount']}")
```

The Python code runs in a WASM sandbox. When it calls `send_notification()` or `log_action()`, execution pauses, the Go tool handler runs, and the result is returned to the Python code. This gives you the flexibility of code generation with the safety of sandboxed execution.

## Quick Start

```bash
# Build (single binary, no Docker needed)
go build -o webhook-demo .

# Start with Ollama (default)
./webhook-demo --provider=ollama --model=llama3

# Or with OpenAI
./webhook-demo --provider=openai --model=gpt-4o

# Or with LiteLLM proxy
./webhook-demo --provider=litellm --litellm-url=http://localhost:4000 --model=gpt-4o
```

## Example Usage

### Register a Tenant

```bash
curl -s -X POST http://localhost:8080/tenants \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "Acme Corp",
    "webhook_rules": {
      "stripe": {
        "notify_on": ["invoice.paid", "charge.failed"],
        "notify_channel": "slack",
        "large_payment_threshold": 10000
      },
      "github": {
        "auto_label_prs": true,
        "notify_on_release": true
      }
    }
  }'
```

### Send a Stripe Webhook

```bash
# Save the tenant ID from the response above
TENANT_ID="<tenant-id>"

curl -s -X POST http://localhost:8080/webhooks/stripe \
  -H 'Content-Type: application/json' \
  -H "X-Tenant-ID: $TENANT_ID" \
  -d '{
    "type": "invoice.paid",
    "data": {
      "object": {
        "id": "inv_123",
        "amount_paid": 15000,
        "customer": "cus_456",
        "currency": "usd"
      }
    }
  }'
```

### Send a GitHub Webhook

```bash
curl -s -X POST http://localhost:8080/webhooks/github \
  -H 'Content-Type: application/json' \
  -H "X-Tenant-ID: $TENANT_ID" \
  -d '{
    "action": "opened",
    "pull_request": {
      "number": 42,
      "title": "Add new feature",
      "user": {"login": "developer"},
      "body": "This PR adds webhook support"
    }
  }'
```

### List Events

```bash
# All events
curl -s http://localhost:8080/events | jq

# Events for a specific tenant
curl -s "http://localhost:8080/events?tenant_id=$TENANT_ID" | jq
```

## Configuration

| Flag | Default | Description |
|------|---------|-------------|
| `--port` | `8080` | HTTP server port |
| `--provider` | `ollama` | LLM provider: `ollama`, `openai`, `litellm` |
| `--model` | `llama3` | Model name |
| `--db` | `webhooks.db` | SQLite database path |
| `--litellm-url` | `http://localhost:4000` | LiteLLM proxy URL |

## Stack

- **[gollem](https://github.com/fugue-labs/gollem)** — Go LLM agent framework with structured output, tool use, and middleware
- **[monty-go](https://github.com/fugue-labs/monty-go)** — Python interpreter compiled to WebAssembly, embedded in Go via wazero
- **SQLite** — Embedded database for tenant and event storage (via modernc.org/sqlite, pure Go)
- **OTEL-ready** — gollem includes OpenTelemetry middleware for tracing and metrics

## License

MIT
