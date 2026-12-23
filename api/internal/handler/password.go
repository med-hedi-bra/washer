package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"

	"washer-api/internal/model"
	"washer-api/internal/repository"
)

const resetTTL = time.Hour

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in model.Credentials
	if !decode(w, r, &in) {
		return
	}
	if msg := in.Validate(); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(w, err)
		return
	}
	user, err := h.s.CreateUser(r.Context(), in.Email, string(hash))
	if err != nil {
		fail(w, err) // 409 if the email is taken
		return
	}
	h.startSession(w, r, http.StatusCreated, user)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in model.Credentials
	if !decode(w, r, &in) {
		return
	}
	user, err := h.s.GetUserByEmail(r.Context(), model.NormalizeEmail(in.Email))
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		fail(w, err)
		return
	}
	// An unknown email or a Google-only account has an empty hash, which never matches.
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)) != nil {
		writeError(w, http.StatusUnauthorized, "wrong email or password")
		return
	}
	h.startSession(w, r, http.StatusOK, user)
}

// forgotPassword emails a reset link. It answers 204 even for an unknown email,
// so it cannot be used to find out who has an account.
func (h *Handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &in) {
		return
	}
	user, err := h.s.GetUserByEmail(r.Context(), model.NormalizeEmail(in.Email))
	if errors.Is(err, repository.ErrNotFound) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	token, err := newToken()
	if err == nil {
		err = h.s.CreatePasswordReset(r.Context(), hashToken(token), user.ID, resetTTL)
	}
	if err != nil {
		fail(w, err)
		return
	}
	body := "Someone asked to reset your Washer password.\n\n" +
		"Choose a new one here (the link works once, for 1 hour):\n" +
		h.publicURL + "/?reset=" + token + "\n\n" +
		"If it was not you, ignore this email."
	// In the background: sending is slow, and waiting would reveal that the account exists.
	go func() {
		if err := h.mailer.Send(user.Email, "Reset your Washer password", body); err != nil {
			slog.Error("send reset email", "err", err)
		}
	}()
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	if msg := model.ValidatePassword(in.Password); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(w, err)
		return
	}
	err = h.s.ResetPassword(r.Context(), hashToken(in.Token), string(hash))
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusUnprocessableEntity, "this reset link is invalid or expired")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// hashToken is what the database keeps, so reading it does not give usable reset links.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
