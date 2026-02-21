package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

// ValidateShopifySignature validates a Shopify webhook HMAC signature.
func ValidateShopifySignature(payload []byte, signature, secret string) error {
	if secret == "" {
		return nil // No secret configured, skip validation.
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(signature)) {
		return fmt.Errorf("invalid shopify signature")
	}
	return nil
}
