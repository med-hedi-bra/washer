package repository

import (
	"context"
	"time"

	"washer-api/internal/model"
)

// LaundromatsStats returns, for each laundromat of the user, its machines now and its usage since `since`.
// The busiest come first.
func (d *DB) LaundromatsStats(ctx context.Context, userID int64, since time.Time) ([]model.LaundromatsStats, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	out := []model.LaundromatsStats{}
	// Machines and usages are counted in separate subqueries: joining both would multiply the rows.
	err := tx.Raw(`
		SELECT l.id, l.name,
		       COALESCE(m.machines, 0) AS machines,
		       COALESCE(m.in_use, 0) AS in_use,
		       COALESCE(m.out_of_service, 0) AS out_of_service,
		       COALESCE(u.cycles, 0) AS cycles,
		       COALESCE(u.revenue_cents, 0) AS revenue_cents
		FROM laundromats l
		LEFT JOIN (
			SELECT laundromat_id, COUNT(*) AS machines,
			       COUNT(*) FILTER (WHERE status = ?) AS in_use,
			       COUNT(*) FILTER (WHERE status = ?) AS out_of_service
			FROM machines GROUP BY laundromat_id
		) m ON m.laundromat_id = l.id
		LEFT JOIN (
			SELECT laundromat_id, COUNT(*) AS cycles, SUM(price_cents) AS revenue_cents
			FROM usages WHERE started_at >= ? GROUP BY laundromat_id
		) u ON u.laundromat_id = l.id
		WHERE l.user_id = ?
		ORDER BY cycles DESC, l.id`,
		model.StatusInUse, model.StatusOutOfService, since, userID).Scan(&out).Error
	return out, mapErr(err)
}

// DailyStats groups the user's usage since `since` by calendar day in the given time zone.
// Days without any cycle are not returned.
func (d *DB) DailyStats(ctx context.Context, userID int64, since time.Time, timeZone string) ([]model.DailyStats, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	out := []model.DailyStats{}
	err := tx.Raw(`
		SELECT to_char(u.started_at AT TIME ZONE ?, 'YYYY-MM-DD') AS date,
		       COUNT(*) AS cycles, SUM(u.price_cents) AS revenue_cents
		FROM usages u
		JOIN laundromats l ON l.id = u.laundromat_id
		WHERE l.user_id = ? AND u.started_at >= ?
		GROUP BY 1`,
		timeZone, userID, since).Scan(&out).Error
	return out, mapErr(err)
}
