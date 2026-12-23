package model

// Stats is the dashboard of one user, over the last Days calendar days (today included).
// The definition of each metric is in docs/STATS.md.
type Stats struct {
	Days         int                `json:"days"`
	Cycles       int64              `json:"cycles"`
	RevenueCents int64              `json:"revenue_cents"`
	Machines     MachineCounts      `json:"machines"` // right now, whatever the period
	Daily        []DailyStats       `json:"daily"`    // one entry per day, oldest first, zeros included
	Laundromats  []LaundromatsStats `json:"laundromats"`
}

type MachineCounts struct {
	Available    int64 `json:"available"`
	InUse        int64 `json:"in_use"`
	OutOfService int64 `json:"out_of_service"`
}

type DailyStats struct {
	Date         string `json:"date"` // YYYY-MM-DD
	Cycles       int64  `json:"cycles"`
	RevenueCents int64  `json:"revenue_cents"`
}

type LaundromatsStats struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Machines     int64  `json:"machines"`
	InUse        int64  `json:"in_use"`
	OutOfService int64  `json:"out_of_service"`
	Cycles       int64  `json:"cycles"`
	RevenueCents int64  `json:"revenue_cents"`
}
