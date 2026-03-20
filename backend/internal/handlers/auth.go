package handlers

import (
	"log/slog"

	"dharmaai/backend/internal/auth"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AuthHandler handles authentication-related routes.
type AuthHandler struct {
	firebase *auth.FirebaseClient
	pool     *pgxpool.Pool
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(firebase *auth.FirebaseClient, pool *pgxpool.Pool) *AuthHandler {
	return &AuthHandler{firebase: firebase, pool: pool}
}

// VerifyRequest is the request body for POST /auth/verify.
type VerifyRequest struct {
	IDToken string `json:"id_token"`
}

// VerifyResponse is the response for POST /auth/verify.
type VerifyResponse struct {
	UserID   string `json:"user_id"`
	FireUID  string `json:"firebase_uid"`
	Phone    string `json:"phone,omitempty"`
	Language string `json:"preferred_language"`
	IsNew    bool   `json:"is_new"`
}

// Verify godoc
// POST /auth/verify
// Verifies a Firebase ID token and upserts the user record.
func (h *AuthHandler) Verify(c *fiber.Ctx) error {
	var req VerifyRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "invalid request body",
		})
	}

	if req.IDToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "id_token is required",
		})
	}

	// Verify token with Firebase
	token, err := h.firebase.VerifyIDToken(c.Context(), req.IDToken)
	if err != nil {
		slog.Warn("Firebase token verification failed", "err", err)
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "invalid or expired token",
		})
	}

	// Check if database is available
	if h.pool == nil {
		slog.Error("Database not available")
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			"error": "database not available",
		})
	}

	// Upsert user in PostgreSQL
	var userID string
	var language string
	var isNew bool

	err = h.pool.QueryRow(c.Context(), `
		INSERT INTO users (firebase_uid, phone, preferred_language)
		VALUES ($1, $2, 'en')
		ON CONFLICT (firebase_uid) DO UPDATE
			SET phone = EXCLUDED.phone
		RETURNING id, preferred_language
	`, token.UID, token.Phone).Scan(&userID, &language)

	if err != nil {
		// Check if this was an insert (new user) by trying a fresh select
		err2 := h.pool.QueryRow(c.Context(),
			`SELECT id, preferred_language FROM users WHERE firebase_uid = $1`,
			token.UID,
		).Scan(&userID, &language)
		if err2 != nil {
			slog.Error("DB upsert user failed", "err", err, "uid", token.UID)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "could not create user record",
			})
		}
	}

	slog.Info("User authenticated", "user_id", userID, "firebase_uid", token.UID)

	return c.JSON(VerifyResponse{
		UserID:   userID,
		FireUID:  token.UID,
		Phone:    token.Phone,
		Language: language,
		IsNew:    isNew,
	})
}

// UpdateLanguage godoc
// POST /auth/language
// Updates the user's preferred language.
func (h *AuthHandler) UpdateLanguage(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)

	var req struct {
		Language string `json:"language"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid body"})
	}

	validLangs := map[string]bool{
		"en": true, "hi": true, "te": true, "ta": true,
		"kn": true, "bn": true, "ml": true, "mr": true,
		"gu": true, "pa": true,
	}
	if !validLangs[req.Language] {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "unsupported language code",
		})
	}

	_, err := h.pool.Exec(c.Context(),
		`UPDATE users SET preferred_language = $1 WHERE id = $2`,
		req.Language, userID,
	)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "update failed"})
	}

	return c.JSON(fiber.Map{"language": req.Language})
}
