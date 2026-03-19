package middleware

import (
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// DistressKeywords — if any match, route to safe response mode.
// Per 06_AGENT_RULES.md spec.
var distressKeywords = []string{
	"suicide", "kill myself", "end my life", "can't go on",
	"no reason to live", "want to die", "self harm",
}

// ContainsDistress returns true if text contains any distress keywords.
// Exported so ws/handler.go can use it without a Fiber context.
func ContainsDistress(text string) bool {
	lower := strings.ToLower(text)
	for _, kw := range distressKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// ModerationResult holds flags set by the moderation middleware.
type ModerationResult struct {
	IsDistress bool
	IsMedical  bool
}

// ModerationMiddleware checks the incoming message body for distress signals.
// Sets "moderation" in c.Locals for downstream handlers.
func ModerationMiddleware(c *fiber.Ctx) error {
	// Only check POST bodies with a "message" field
	body := string(c.Body())
	lower := strings.ToLower(body)

	result := &ModerationResult{}

	for _, kw := range distressKeywords {
		if strings.Contains(lower, kw) {
			result.IsDistress = true
			slog.Warn("Distress signal detected",
				"keyword", kw,
				"session", c.Locals("session_id"),
			)
			break
		}
	}

	// Professional advice disclaimer triggers
	medicalTriggers := []string{"medicine", "doctor", "lawyer", "legal", "invest", "stock market", "loan"}
	for _, t := range medicalTriggers {
		if strings.Contains(lower, t) {
			result.IsMedical = true
			break
		}
	}

	c.Locals("moderation", result)
	return c.Next()
}
