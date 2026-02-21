// Package webhook provides webhook signature validation and payload parsing.
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// ValidateStripeSignature validates a Stripe webhook signature.
// In production, use stripe-go's official verification. This is a simplified
// implementation for demonstration purposes.
func ValidateStripeSignature(payload []byte, signature, secret string) error {
	if secret == "" {
		return nil // No secret configured, skip validation.
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(signature)) {
		return fmt.Errorf("invalid stripe signature")
	}
	return nil
}
