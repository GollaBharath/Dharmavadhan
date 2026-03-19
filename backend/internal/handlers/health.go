package handlers

import (
	"runtime"
	"time"

	"github.com/gofiber/fiber/v2"
)

var startTime = time.Now()

// Health godoc
// GET /health
// Returns service health status and basic runtime info.
func Health(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"status":  "ok",
		"service": "dharmaai-backend",
		"uptime":  time.Since(startTime).String(),
		"go":      runtime.Version(),
	})
}
