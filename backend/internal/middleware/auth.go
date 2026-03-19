package middleware

import (
	"log/slog"
	"strings"

	"dharmaai/backend/internal/auth"

	"github.com/gofiber/fiber/v2"
)

// AuthMiddleware returns a Fiber handler that verifies Firebase JWT tokens.
// Reads from Authorization: Bearer <token> header.
// Sets "user_id" and "firebase_uid" in c.Locals for downstream handlers.
func AuthMiddleware(firebase *auth.FirebaseClient) fiber.Handler {
	return func(c *fiber.Ctx) error {
		authHeader := c.Get("Authorization")
		if authHeader == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "missing Authorization header",
			})
		}

		// Strip "Bearer " prefix
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "invalid Authorization format — use 'Bearer <token>'",
			})
		}
		idToken := parts[1]

		token, err := firebase.VerifyIDToken(c.Context(), idToken)
		if err != nil {
			slog.Warn("Auth middleware: invalid token", "err", err, "ip", c.IP())
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "invalid or expired token",
			})
		}

		// Downstream handlers read these from c.Locals
		c.Locals("firebase_uid", token.UID)
		// Note: actual DB user_id is resolved in handlers that need it
		// to avoid a DB hit on every request

		return c.Next()
	}
}
