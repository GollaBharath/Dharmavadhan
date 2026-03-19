package middleware

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
)

// RateLimitMiddleware implements a simple per-IP in-memory rate limiter.
// For production, replace with Redis-backed sliding window.
// Per spec: implement simple rate tracking.
func RateLimitMiddleware(maxPerMinute int) fiber.Handler {
	type entry struct {
		count     int
		windowEnd time.Time
	}
	// Simple in-memory map (good enough for prototype on home server)
	// In production, move to Redis INCR + EXPIRE
	counters := make(map[string]*entry)

	return func(c *fiber.Ctx) error {
		key := c.IP()
		now := time.Now()

		e, exists := counters[key]
		if !exists || now.After(e.windowEnd) {
			counters[key] = &entry{
				count:     1,
				windowEnd: now.Add(time.Minute),
			}
			return c.Next()
		}

		e.count++
		if e.count > maxPerMinute {
			c.Set("Retry-After", fmt.Sprintf("%d", int(time.Until(e.windowEnd).Seconds())))
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "rate limit exceeded — please wait a moment",
			})
		}

		return c.Next()
	}
}
