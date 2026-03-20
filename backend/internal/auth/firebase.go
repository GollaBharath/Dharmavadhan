package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	firebase "firebase.google.com/go/v4"
	firebaseAuth "firebase.google.com/go/v4/auth"
	"google.golang.org/api/option"
)

// FirebaseClient wraps the Firebase auth client.
type FirebaseClient struct {
	client *firebaseAuth.Client
	// devMode skips real verification when no Firebase credentials are provided
	devMode bool
}

// NewFirebaseClient initialises Firebase Auth.
// If serviceAccountJSON is empty and we're in dev mode, returns a pass-through client.
func NewFirebaseClient(ctx context.Context, projectID, serviceAccountJSON string, devMode bool) (*FirebaseClient, error) {
	if serviceAccountJSON == "" || projectID == "" {
		if devMode {
			slog.Warn("Firebase credentials not set — running in DEV MODE (auth bypassed)")
			return &FirebaseClient{devMode: true}, nil
		}
		return nil, fmt.Errorf("FIREBASE_PROJECT_ID and FIREBASE_SERVICE_ACCOUNT_JSON are required in production")
	}

	var app *firebase.App
	var err error

	// serviceAccountJSON can be a file path or raw JSON string
	var opt option.ClientOption
	if len(serviceAccountJSON) > 0 && serviceAccountJSON[0] == '{' {
		// Raw JSON string
		opt = option.WithCredentialsJSON([]byte(serviceAccountJSON))
	} else {
		// File path
		opt = option.WithCredentialsFile(serviceAccountJSON)
	}

	app, err = firebase.NewApp(ctx, &firebase.Config{ProjectID: projectID}, opt)
	if err != nil {
		return nil, fmt.Errorf("init firebase app: %w", err)
	}

	client, err := app.Auth(ctx)
	if err != nil {
		return nil, fmt.Errorf("init firebase auth: %w", err)
	}

	slog.Info("Firebase Auth initialised", "project", projectID)
	return &FirebaseClient{client: client}, nil
}

// VerifiedToken holds the verified Firebase token claims.
type VerifiedToken struct {
	UID   string
	Phone string
}

// VerifyIDToken verifies a Firebase ID token string and returns claims.
func (f *FirebaseClient) VerifyIDToken(ctx context.Context, idToken string) (*VerifiedToken, error) {
	if f.devMode {
		// In dev mode, extract UID from token without verification
		// This allows testing with real Firebase tokens even without service account
		uid := extractUIDFromToken(idToken)
		slog.Debug("DEV MODE: extracted UID from token", "uid", uid)
		return &VerifiedToken{UID: uid, Phone: ""}, nil
	}

	if f.client == nil {
		return nil, fmt.Errorf("firebase client not initialized")
	}

	token, err := f.client.VerifyIDToken(ctx, idToken)
	if err != nil {
		return nil, fmt.Errorf("verify firebase token: %w", err)
	}

	phone, _ := token.Claims["phone_number"].(string)

	return &VerifiedToken{
		UID:   token.UID,
		Phone: phone,
	}, nil
}

// extractUIDFromToken extracts the UID from a JWT token without verification.
// Used in dev mode to allow testing with real Firebase tokens.
func extractUIDFromToken(idToken string) string {
	// JWT format: header.payload.signature
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		// If it's not a JWT, treat it as a plain UID (for simple dev testing)
		if len(idToken) <= 128 {
			return idToken
		}
		// If it's too long, hash it or truncate
		return idToken[:128]
	}

	// Decode the payload (second part)
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		slog.Warn("Failed to decode JWT payload in dev mode", "err", err)
		return "dev-user-" + parts[1][:20]
	}

	// Parse the JSON to extract user_id or sub
	var claims map[string]interface{}
	if err := json.Unmarshal(payload, &claims); err != nil {
		slog.Warn("Failed to parse JWT claims in dev mode", "err", err)
		return "dev-user-" + parts[1][:20]
	}

	// Try user_id first, then sub (both are used by Firebase)
	if uid, ok := claims["user_id"].(string); ok {
		return uid
	}
	if sub, ok := claims["sub"].(string); ok {
		return sub
	}

	slog.Warn("No UID found in JWT claims")
	return "dev-user-unknown"
}
