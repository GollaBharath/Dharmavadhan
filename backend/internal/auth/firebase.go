package auth

import (
	"context"
	"fmt"
	"log/slog"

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
		// In dev mode, treat the token as a raw UID for testing
		slog.Debug("DEV MODE: treating token as UID", "uid", idToken)
		return &VerifiedToken{UID: idToken, Phone: ""}, nil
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
