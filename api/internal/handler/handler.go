package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"

	"washer-api/internal/docs"
	"washer-api/internal/mailer"
	"washer-api/internal/model"
	"washer-api/internal/push"
	"washer-api/internal/repository"
	"washer-api/internal/sms"
)

type Handler struct {
	s         *repository.DB
	publicURL string        // base URL put in QR codes
	cycle     time.Duration // cycle length given to a new laundromat that does not say (CYCLE_SECONDS)

	googleClientID string // accepted audience of Google ID tokens
	mailer         mailer.Mailer
	push           push.Sender
	sms            sms.Sender
}

// New returns the fully wired http.Handler (routes + middleware).
func New(s *repository.DB, publicURL string, cycle time.Duration, googleClientID string, m mailer.Mailer, p push.Sender, t sms.Sender) http.Handler {
	h := &Handler{s: s, publicURL: strings.TrimRight(publicURL, "/"), cycle: cycle, googleClientID: googleClientID, mailer: m, push: p, sms: t}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /openapi.yaml", docs.Spec)
	mux.HandleFunc("GET /docs", docs.UI)
	mux.HandleFunc("POST /auth/google", h.loginGoogle)
	mux.HandleFunc("POST /auth/register", h.register)
	mux.HandleFunc("POST /auth/login", h.login)
	mux.HandleFunc("POST /auth/forgot-password", h.forgotPassword)
	mux.HandleFunc("POST /auth/reset-password", h.resetPassword)
	mux.HandleFunc("POST /auth/logout", h.requireLogin(h.logout))
	mux.HandleFunc("GET /stats", h.requireLogin(h.stats))
	mux.HandleFunc("POST /laundromats", h.requireLogin(h.createLaundromat))
	mux.HandleFunc("GET /laundromats", h.requireLogin(h.listLaundromats))
	mux.HandleFunc("GET /laundromats/{id}", h.requireLogin(h.getLaundromat))
	mux.HandleFunc("PUT /laundromats/{id}", h.requireLogin(h.updateLaundromat))
	mux.HandleFunc("DELETE /laundromats/{id}", h.requireLogin(h.deleteLaundromat))
	mux.HandleFunc("GET /laundromats/{id}/usages", h.requireLogin(h.listUsages))
	mux.HandleFunc("POST /laundromats/{id}/machines", h.requireLogin(h.createMachine))
	mux.HandleFunc("GET /laundromats/{id}/machines", h.requireLogin(h.listMachines))
	mux.HandleFunc("GET /machines/{id}", h.requireLogin(h.getMachine))
	mux.HandleFunc("PUT /machines/{id}", h.requireLogin(h.updateMachine))
	mux.HandleFunc("PATCH /machines/{id}/status", h.requireLogin(h.updateStatus))
	// Public on purpose: customers scan the QR code without an account.
	mux.HandleFunc("POST /machines/{id}/start", h.startMachine)
	mux.HandleFunc("GET /machines/{id}/status", h.machineStatus) // the scan page polls it for the countdown
	mux.HandleFunc("GET /machines/{id}/qr.png", h.machineQR)     // opened as a plain link, so it cannot send a token
	mux.HandleFunc("GET /notification-options", h.notificationOptions)
	mux.HandleFunc("POST /machines/{id}/sms", h.subscribeSMS)
	mux.HandleFunc("POST /machines/{id}/push", h.subscribePush)
	return cors(recoverer(logger(mux)))
}

// ---- handlers ----

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	if err := h.s.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) createLaundromat(w http.ResponseWriter, r *http.Request) {
	var in model.NewLaundromat
	if !decode(w, r, &in) {
		return
	}
	if in.CycleSeconds == 0 { // not given: use the server default
		in.CycleSeconds = int(h.cycle.Seconds())
	}
	if msg := in.Validate(); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	s, err := h.s.CreateLaundromat(r.Context(), currentUser(r).ID, in)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, s)
}

func (h *Handler) listLaundromats(w http.ResponseWriter, r *http.Request) {
	list, err := h.s.ListLaundromats(r.Context(), currentUser(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) getLaundromat(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	s, err := h.s.GetLaundromat(r.Context(), currentUser(r).ID, id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *Handler) updateLaundromat(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in model.NewLaundromat
	if !decode(w, r, &in) {
		return
	}
	if msg := in.Validate(); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	s, err := h.s.UpdateLaundromat(r.Context(), currentUser(r).ID, id, in)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *Handler) deleteLaundromat(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.s.DeleteLaundromat(r.Context(), currentUser(r).ID, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

const usageLimit = 100 // how many recent usages the history returns

// listUsages returns the usage history: the last 24 h totals plus the latest usages.
func (h *Handler) listUsages(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.s.GetLaundromat(r.Context(), currentUser(r).ID, id); err != nil { // 404 for unknown or not yours
		fail(w, err)
		return
	}
	cycles, revenue, err := h.s.UsageLast24h(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	usages, err := h.s.ListUsages(r.Context(), id, usageLimit)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cycles_24h": cycles, "revenue_24h_cents": revenue, "usages": usages})
}

func (h *Handler) createMachine(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in model.NewMachine
	if !decode(w, r, &in) {
		return
	}
	if msg := in.Validate(); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	if _, err := h.s.GetLaundromat(r.Context(), currentUser(r).ID, id); err != nil { // 404 if not yours
		fail(w, err)
		return
	}
	m, err := h.s.CreateMachine(r.Context(), id, in)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func (h *Handler) listMachines(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	status := model.Status(r.URL.Query().Get("status"))
	if status != "" && !status.Valid() {
		writeError(w, http.StatusUnprocessableEntity, "invalid status filter")
		return
	}
	if _, err := h.s.GetLaundromat(r.Context(), currentUser(r).ID, id); err != nil { // 404 for unknown laundromat
		fail(w, err)
		return
	}
	list, err := h.s.ListMachines(r.Context(), id, status)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) getMachine(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := h.s.GetMachineOfUser(r.Context(), currentUser(r).ID, id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (h *Handler) updateMachine(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in model.NewMachine
	if !decode(w, r, &in) {
		return
	}
	if msg := in.Validate(); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	if _, err := h.s.GetMachineOfUser(r.Context(), currentUser(r).ID, id); err != nil { // 404 if not yours
		fail(w, err)
		return
	}
	m, err := h.s.UpdateMachine(r.Context(), id, in)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (h *Handler) updateStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Status model.Status `json:"status"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !in.Status.Valid() {
		writeError(w, http.StatusUnprocessableEntity, "status must be one of: available, in_use, out_of_service")
		return
	}
	if _, err := h.s.GetMachineOfUser(r.Context(), currentUser(r).ID, id); err != nil { // 404 if not yours
		fail(w, err)
		return
	}
	m, err := h.s.UpdateMachineStatus(r.Context(), id, in.Status)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// startMachine is what a QR scan triggers: available -> in_use, auto-released after the laundromat's cycle.
func (h *Handler) startMachine(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := h.s.StartMachine(r.Context(), id)
	if errors.Is(err, repository.ErrNotAvailable) {
		writeError(w, http.StatusConflict, "machine is not available (status: "+string(m.Status)+")")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// machineStatus is public (the customer's scan page polls it) and exposes only what a countdown needs.
// It gives the seconds left rather than a timestamp, so the phone's clock does not matter.
func (h *Handler) machineStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := h.s.GetMachine(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	secondsLeft := 0
	if m.Status == model.StatusInUse && m.InUseUntil != nil {
		secondsLeft = max(0, int(math.Ceil(time.Until(*m.InUseUntil).Seconds())))
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": m.Name, "status": m.Status, "seconds_left": secondsLeft})
}

// notificationOptions is public: what the scan page can offer.
func (h *Handler) notificationOptions(w http.ResponseWriter, r *http.Request) {
	key := "" // no Web Push
	if h.push.Enabled() {
		key = h.push.PublicKey // the browser needs it to subscribe
	}
	writeJSON(w, http.StatusOK, map[string]any{"push_key": key, "sms": h.sms.Enabled()})
}

// subscribePush is public (customers have no account): notify this browser when the cycle ends.
func (h *Handler) subscribePush(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if !h.push.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "notifications are not configured")
		return
	}
	var in model.PushSubscription
	if !decode(w, r, &in) {
		return
	}
	if msg := in.Validate(); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	h.subscribe(w, r, id, in)
}

// subscribeSMS is public too: text this number when the cycle ends.
func (h *Handler) subscribeSMS(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if !h.sms.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "SMS are not configured")
		return
	}
	var in struct {
		Phone string `json:"phone"`
	}
	if !decode(w, r, &in) {
		return
	}
	phone, valid := model.NormalizePhone(in.Phone)
	if !valid {
		writeError(w, http.StatusUnprocessableEntity, "phone must be in international format, like +33612345678")
		return
	}
	h.subscribe(w, r, id, model.PushSubscription{Phone: phone})
}

// subscribe saves who to notify at the end of the machine's cycle, by push or by SMS.
func (h *Handler) subscribe(w http.ResponseWriter, r *http.Request, id int64, s model.PushSubscription) {
	if _, err := h.s.GetMachine(r.Context(), id); err != nil { // 404 for unknown machine
		fail(w, err)
		return
	}
	s.MachineID = id
	err := h.s.SavePushSubscription(r.Context(), s)
	switch {
	case errors.Is(err, repository.ErrNotRunning):
		writeError(w, http.StatusConflict, "machine is not running a cycle")
	case errors.Is(err, repository.ErrDuplicate):
		writeError(w, http.StatusConflict, "someone else is already being notified for this cycle")
	case errors.Is(err, repository.ErrTooMany):
		writeError(w, http.StatusTooManyRequests, "SMS limit reached for today")
	case err != nil:
		fail(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// machineQR returns a PNG QR code of the scan page URL for this machine.
func (h *Handler) machineQR(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.s.GetMachine(r.Context(), id); err != nil { // 404 for unknown machine
		fail(w, err)
		return
	}
	png, err := qrcode.Encode(h.publicURL+"/?scan="+strconv.FormatInt(id, 10), qrcode.Medium, 256)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(png)
}

// ---- helpers ----

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, repository.ErrDuplicate):
		writeError(w, http.StatusConflict, "already exists")
	default:
		slog.Error("internal error", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// ---- middleware ----

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(c int) { s.code = c; s.ResponseWriter.WriteHeader(c) }

// cors lets the UI (another origin, e.g. :5173) call this API from the browser.
// Browsers send an OPTIONS "preflight" before PUT/PATCH/JSON POST; we answer it here.
// "*" is fine in dev: auth uses a Bearer header, not cookies. Restrict it before going public.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(sw, r)
		slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.code, "dur", time.Since(start))
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic", "value", rec)
				writeError(w, http.StatusInternalServerError, "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
