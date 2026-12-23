package handler

import (
	"net/http"
	"strconv"
	"time"

	"washer-api/internal/model"
)

const maxStatsDays = 90

// stats returns the dashboard of the logged-in user: GET /stats?days=7&tz=Europe/Paris.
func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	days, loc, msg := statsParams(r)
	if msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	// Midnight of the first day, in the user's time zone.
	now := time.Now().In(loc)
	since := time.Date(now.Year(), now.Month(), now.Day()-(days-1), 0, 0, 0, 0, loc)

	userID := currentUser(r).ID
	laundromats, err := h.s.LaundromatsStats(r.Context(), userID, since)
	if err != nil {
		fail(w, err)
		return
	}
	daily, err := h.s.DailyStats(r.Context(), userID, since, loc.String())
	if err != nil {
		fail(w, err)
		return
	}

	out := model.Stats{Days: days, Daily: fillDays(daily, since, days), Laundromats: laundromats}
	for _, l := range laundromats {
		out.Cycles += l.Cycles
		out.RevenueCents += l.RevenueCents
		out.Machines.InUse += l.InUse
		out.Machines.OutOfService += l.OutOfService
		out.Machines.Available += l.Machines - l.InUse - l.OutOfService
	}
	writeJSON(w, http.StatusOK, out)
}

// statsParams reads ?days= (default 7) and ?tz= (default UTC). msg is set if one is invalid.
func statsParams(r *http.Request) (days int, loc *time.Location, msg string) {
	days = 7
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxStatsDays {
			return 0, nil, "days must be between 1 and 90"
		}
		days = n
	}
	// "" loads as UTC. "Local" is Go-only: Postgres would not understand it.
	name := r.URL.Query().Get("tz")
	loc, err := time.LoadLocation(name)
	if err != nil || name == "Local" {
		return 0, nil, "unknown time zone"
	}
	return days, loc, ""
}

// fillDays returns one entry per day from `since`, with zeros for the days without any cycle.
func fillDays(found []model.DailyStats, since time.Time, days int) []model.DailyStats {
	byDate := map[string]model.DailyStats{}
	for _, d := range found {
		byDate[d.Date] = d
	}
	out := make([]model.DailyStats, days)
	for i := range out {
		date := since.AddDate(0, 0, i).Format(time.DateOnly)
		out[i] = byDate[date]
		out[i].Date = date
	}
	return out
}
