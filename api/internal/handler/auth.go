package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"washer-api/internal/model"

	"washer-api/internal/repository"
)

const sessionTTL = 7 * 24 * time.Hour

var googleClient = &http.Client{Timeout: 5 * time.Second}

// loginGoogle exchanges a Google ID token (from the "Sign in with Google" button) for our own session token.
func (h *Handler) loginGoogle(w http.ResponseWriter, r *http.Request) {
	if h.googleClientID == "" {
		writeError(w, http.StatusServiceUnavailable, "google login is not configured")
		return
	}
	var in struct {
		Credential string `json:"credential"`
	}
	if !decode(w, r, &in) {
		return
	}
	email, name, err := h.verifyGoogleToken(in.Credential)
	if err != nil {
		slog.Warn("google login refused", "err", err)
		writeError(w, http.StatusUnauthorized, "invalid google token")
		return
	}
	user, err := h.s.UpsertUser(r.Context(), model.NormalizeEmail(email), name)
	if err == nil {
		err = h.s.VerifyEmailByGoogle(r.Context(), user.ID)
	}
	if err != nil {
		fail(w, err)
		return
	}
	h.startSession(w, r, http.StatusOK, user)
}

// startSession logs the user in: every way of signing in ends here.
func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, code int, user model.User) {
	token, err := newToken()
	if err == nil {
		err = h.s.CreateSession(r.Context(), token, user.ID, sessionTTL)
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, code, map[string]any{"token": token, "user": user})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.s.DeleteSession(r.Context(), bearerToken(r)); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// verifyGoogleToken asks Google to check the token's signature and expiry (tokeninfo endpoint),
// then checks it was issued for our app and that the email is verified.
func (h *Handler) verifyGoogleToken(idToken string) (email, name string, err error) {
	res, err := googleClient.Get("https://oauth2.googleapis.com/tokeninfo?id_token=" + url.QueryEscape(idToken))
	if err != nil {
		return "", "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", "", errors.New("google rejected the token")
	}
	var claims struct {
		Aud           string `json:"aud"`
		Email         string `json:"email"`
		EmailVerified string `json:"email_verified"` // tokeninfo sends "true" as a string
		Name          string `json:"name"`
	}
	if err := json.NewDecoder(res.Body).Decode(&claims); err != nil {
		return "", "", err
	}
	if claims.Aud != h.googleClientID {
		return "", "", errors.New("token was issued for another app")
	}
	if claims.EmailVerified != "true" || claims.Email == "" {
		return "", "", errors.New("email not verified")
	}
	return claims.Email, claims.Name, nil
}

type userKey struct{}

// currentUser returns the logged-in user. Only valid inside a handler wrapped by requireLogin.
func currentUser(r *http.Request) model.User {
	return r.Context().Value(userKey{}).(model.User)
}

// requireLogin lets the request through only with a valid "Authorization: Bearer <session token>",
// and makes the user available to the handler through currentUser.
func (h *Handler) requireLogin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := h.s.GetUserByToken(r.Context(), bearerToken(r))
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				writeError(w, http.StatusUnauthorized, "login required")
			} else {
				fail(w, err)
			}
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	}
}

func bearerToken(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
