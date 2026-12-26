package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"washer-api/internal/model"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrDuplicate    = errors.New("duplicate")
	ErrNotAvailable = errors.New("machine not available") // start requested but status is not `available`
	ErrNotRunning   = errors.New("no running cycle")      // nothing to be notified about
	ErrTooMany      = errors.New("too many SMS")          // daily limit reached
)

const queryTimeout = 5 * time.Second

type DB struct{ db *gorm.DB }

// Open connects to Postgres and auto-migrates the schema from the model structs.
func Open(dsn string) (*DB, error) {
	g, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		TranslateError: true,                                  // map driver errors to gorm.ErrDuplicatedKey etc.
		Logger:         logger.Default.LogMode(logger.Silent), // errors are mapped and logged by handlers,
	})
	if err != nil {
		return nil, err
	}
	if err := g.AutoMigrate(&model.Laundromat{}, &model.Machine{}, &model.User{}, &model.Session{}, &model.Usage{}, &model.PasswordReset{}, &model.PushSubscription{}, &model.SMSLog{}); err != nil {
		return nil, err
	}
	return &DB{db: g}, nil
}

func (d *DB) Close() error {
	sqlDB, err := d.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func (d *DB) ctx(ctx context.Context) (*gorm.DB, context.CancelFunc) {
	c, cancel := context.WithTimeout(ctx, queryTimeout)
	return d.db.WithContext(c), cancel
}

func (d *DB) Ping(ctx context.Context) error {
	sqlDB, err := d.db.DB()
	if err != nil {
		return err
	}
	c, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	return sqlDB.PingContext(c)
}

func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, gorm.ErrRecordNotFound), errors.Is(err, gorm.ErrForeignKeyViolated):
		return ErrNotFound
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return ErrDuplicate
	}
	return err
}

func (d *DB) CreateLaundromat(ctx context.Context, userID int64, n model.NewLaundromat) (model.Laundromat, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	s := model.Laundromat{
		Name: n.Name, Address: n.Address, City: n.City,
		CycleSeconds: n.CycleSeconds, PriceCents: n.PriceCents, UserID: &userID,
	}
	err := tx.Create(&s).Error
	return s, mapErr(err)
}

// ListLaundromats returns only the laundromats owned by userID.
func (d *DB) ListLaundromats(ctx context.Context, userID int64) ([]model.Laundromat, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	out := []model.Laundromat{}
	err := tx.Where("user_id = ?", userID).Order("id").Find(&out).Error
	return out, mapErr(err)
}

// GetLaundromat returns ErrNotFound if the laundromat does not exist or belongs to someone else.
func (d *DB) GetLaundromat(ctx context.Context, userID, id int64) (model.Laundromat, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	var s model.Laundromat
	err := tx.Where("user_id = ?", userID).First(&s, id).Error
	return s, mapErr(err)
}

// UpdateLaundromat replaces name, address, city and settings. ErrNotFound if it is not the user's.
func (d *DB) UpdateLaundromat(ctx context.Context, userID, id int64, n model.NewLaundromat) (model.Laundromat, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	res := tx.Model(&model.Laundromat{}).Where("id = ? AND user_id = ?", id, userID).
		Updates(map[string]any{
			"name": n.Name, "address": n.Address, "city": n.City,
			"cycle_seconds": n.CycleSeconds, "price_cents": n.PriceCents, // a map, so a price of 0 is written too
		})
	if res.Error != nil {
		return model.Laundromat{}, mapErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return model.Laundromat{}, ErrNotFound
	}
	return d.GetLaundromat(ctx, userID, id)
}

// DeleteLaundromat removes it with its machines and usage history (ON DELETE CASCADE).
func (d *DB) DeleteLaundromat(ctx context.Context, userID, id int64) error {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	res := tx.Where("user_id = ?", userID).Delete(&model.Laundromat{}, id)
	if res.Error != nil {
		return mapErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (d *DB) CreateMachine(ctx context.Context, laundromatID int64, n model.NewMachine) (model.Machine, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	m := model.Machine{
		LaundromatID: laundromatID, Name: n.Name, Type: n.Type, CapacityKg: n.CapacityKg,
		Status: model.StatusAvailable, StatusUpdatedAt: time.Now(),
	}
	err := tx.Create(&m).Error
	return m, mapErr(err)
}

// ListMachines returns a laundromat's machines; status may be empty (no filter).
func (d *DB) ListMachines(ctx context.Context, laundromatID int64, status model.Status) ([]model.Machine, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	q := tx.Where("laundromat_id = ?", laundromatID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	out := []model.Machine{}
	err := q.Order("id").Find(&out).Error
	return out, mapErr(err)
}

func (d *DB) GetMachine(ctx context.Context, id int64) (model.Machine, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	var m model.Machine
	err := tx.First(&m, id).Error
	return m, mapErr(err)
}

// GetMachineOfUser is GetMachine for logged-in users: ErrNotFound if the machine's laundromat is not theirs.
func (d *DB) GetMachineOfUser(ctx context.Context, userID, id int64) (model.Machine, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	var m model.Machine
	err := tx.Joins("JOIN laundromats ON laundromats.id = machines.laundromat_id").
		Where("laundromats.user_id = ?", userID).First(&m, id).Error
	return m, mapErr(err)
}

// UpdateMachine edits name, type and capacity. Status is not touched (see UpdateMachineStatus).
func (d *DB) UpdateMachine(ctx context.Context, id int64, n model.NewMachine) (model.Machine, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	// map so that a nil capacity_kg is written as NULL (a struct would skip it)
	res := tx.Model(&model.Machine{}).Where("id = ?", id).
		Updates(map[string]any{"name": n.Name, "type": n.Type, "capacity_kg": n.CapacityKg})
	if res.Error != nil {
		return model.Machine{}, mapErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return model.Machine{}, ErrNotFound
	}
	return d.GetMachine(ctx, id)
}

func (d *DB) UpdateMachineStatus(ctx context.Context, id int64, s model.Status) (model.Machine, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	err := tx.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.Machine{}).Where("id = ?", id).
			Updates(map[string]any{"status": s, "status_updated_at": time.Now(), "in_use_until": nil})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		// The cycle was stopped by hand: nobody should be told it is done.
		return tx.Delete(&model.PushSubscription{}, "machine_id = ?", id).Error
	})
	if err != nil {
		return model.Machine{}, mapErr(err)
	}
	return d.GetMachine(ctx, id)
}

// StartMachine moves an `available` machine to `in_use` for its laundromat's cycle and records a usage.
// The WHERE makes it atomic: two simultaneous scans cannot both win.
// Returns ErrNotAvailable (with the machine) if it was busy.
func (d *DB) StartMachine(ctx context.Context, id int64) (model.Machine, error) {
	m, err := d.GetMachine(ctx, id) // 404 for an unknown id
	if err != nil {
		return m, err
	}
	tx, cancel := d.ctx(ctx)
	defer cancel()
	var l model.Laundromat
	if err := tx.First(&l, m.LaundromatID).Error; err != nil {
		return m, mapErr(err)
	}

	now := time.Now()
	started := false
	err = tx.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.Machine{}).Where("id = ? AND status = ?", id, model.StatusAvailable).
			Updates(map[string]any{
				"status": model.StatusInUse, "status_updated_at": now,
				"in_use_until": now.Add(time.Duration(l.CycleSeconds) * time.Second),
			})
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		started = true
		if err := tx.Delete(&model.PushSubscription{}, "machine_id = ?", id).Error; err != nil {
			return err
		}
		return tx.Create(&model.Usage{
			MachineID: id, LaundromatID: l.ID, StartedAt: now,
			DurationSeconds: l.CycleSeconds, PriceCents: l.PriceCents,
		}).Error
	})
	if err != nil {
		return model.Machine{}, mapErr(err)
	}
	m, err = d.GetMachine(ctx, id)
	if err == nil && !started {
		err = ErrNotAvailable
	}
	return m, err
}

// ListUsages returns the latest usages of a laundromat, newest first, with the machine name.
func (d *DB) ListUsages(ctx context.Context, laundromatID int64, limit int) ([]model.Usage, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	out := []model.Usage{}
	err := tx.Table("usages").Select("usages.*, machines.name AS machine_name").
		Joins("JOIN machines ON machines.id = usages.machine_id").
		Where("usages.laundromat_id = ?", laundromatID).
		Order("usages.started_at DESC").Limit(limit).Find(&out).Error
	return out, mapErr(err)
}

// UsageLast24h counts the cycles started in the last 24 hours and adds up their prices.
func (d *DB) UsageLast24h(ctx context.Context, laundromatID int64) (cycles, revenueCents int64, err error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	err = tx.Model(&model.Usage{}).Select("COUNT(*), COALESCE(SUM(price_cents), 0)").
		Where("laundromat_id = ? AND started_at > ?", laundromatID, time.Now().Add(-24*time.Hour)).
		Row().Scan(&cycles, &revenueCents)
	return cycles, revenueCents, mapErr(err)
}

// SavePushSubscription asks for a notification at the end of the machine's running cycle.
// ErrNotRunning without a timed cycle, ErrDuplicate if someone else asked first,
// ErrTooMany if it is an SMS over the daily limits.
func (d *DB) SavePushSubscription(ctx context.Context, p model.PushSubscription) error {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	err := tx.Transaction(func(tx *gorm.DB) error {
		// Lock the machine so the cycle cannot be released while the subscription is being saved.
		var m model.Machine
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("status = ? AND in_use_until IS NOT NULL", model.StatusInUse).First(&m, p.MachineID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotRunning
		}
		if err != nil {
			return err
		}
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&p)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 1 {
			if p.Phone == "" {
				return nil
			}
			return countSMS(tx, p.Phone) // over the limit: the transaction undoes the subscription
		}
		// The machine already has one: fine if it is the same customer asking again.
		err = tx.First(&model.PushSubscription{}, "machine_id = ? AND endpoint = ? AND phone = ?", p.MachineID, p.Endpoint, p.Phone).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrDuplicate
		}
		return err
	})
	return mapErr(err)
}

// Anyone can start a cycle and type any number, so SMS (which cost money) are limited.
const (
	smsPerPhonePerDay = 3
	smsPerDay         = 100
)

// countSMS records one SMS to phone, or returns ErrTooMany.
func countSMS(tx *gorm.DB, phone string) error {
	if err := tx.Delete(&model.SMSLog{}, "created_at < ?", time.Now().Add(-24*time.Hour)).Error; err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(phone))
	hash := hex.EncodeToString(sum[:])
	var total, forPhone int64
	if err := tx.Model(&model.SMSLog{}).Count(&total).Error; err != nil {
		return err
	}
	if err := tx.Model(&model.SMSLog{}).Where("phone_hash = ?", hash).Count(&forPhone).Error; err != nil {
		return err
	}
	if total >= smsPerDay || forPhone >= smsPerPhonePerDay {
		return ErrTooMany
	}
	return tx.Create(&model.SMSLog{PhoneHash: hash}).Error
}

// ReleaseExpired sets machines whose cycle is over back to `available`. Returns how many, and the
// subscriptions to notify (deleted here, so each cycle is announced at most once).
func (d *DB) ReleaseExpired(ctx context.Context) (int, []model.PushSubscription, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	var machines []model.Machine
	var subs []model.PushSubscription
	err := tx.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		err := tx.Model(&machines).Clauses(clause.Returning{}).
			Where("status = ? AND in_use_until <= ?", model.StatusInUse, now).
			Updates(map[string]any{"status": model.StatusAvailable, "status_updated_at": now, "in_use_until": nil}).Error
		if err != nil || len(machines) == 0 {
			return err
		}
		names := map[int64]string{}
		ids := []int64{}
		for _, m := range machines {
			names[m.ID] = m.Name
			ids = append(ids, m.ID)
		}
		if err := tx.Clauses(clause.Returning{}).Where("machine_id IN ?", ids).Delete(&subs).Error; err != nil {
			return err
		}
		for i := range subs {
			subs[i].MachineName = names[subs[i].MachineID]
		}
		return nil
	})
	if err != nil {
		return 0, nil, mapErr(err)
	}
	return len(machines), subs, nil
}

// UpsertUser creates the user on first login, or refreshes the name on later ones.
func (d *DB) UpsertUser(ctx context.Context, email, name string) (model.User, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	u := model.User{Email: email, Name: name}
	err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "email"}},
		DoUpdates: clause.AssignmentColumns([]string{"name"}),
	}).Create(&u).Error
	return u, mapErr(err)
}

func (d *DB) CreateSession(ctx context.Context, token string, userID int64, ttl time.Duration) error {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	return mapErr(tx.Create(&model.Session{Token: token, UserID: userID, ExpiresAt: time.Now().Add(ttl)}).Error)
}

// GetUserByToken returns the user of a session that has not expired (ErrNotFound otherwise).
func (d *DB) GetUserByToken(ctx context.Context, token string) (model.User, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	var u model.User
	err := tx.Joins("JOIN sessions ON sessions.user_id = users.id").
		Where("sessions.token = ? AND sessions.expires_at > ?", token, time.Now()).First(&u).Error
	return u, mapErr(err)
}

func (d *DB) DeleteSession(ctx context.Context, token string) error {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	return mapErr(tx.Delete(&model.Session{}, "token = ?", token).Error)
}

// CreateUser registers an email + password account. ErrDuplicate if the email is taken.
func (d *DB) CreateUser(ctx context.Context, email, passwordHash string) (model.User, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	u := model.User{Email: email, PasswordHash: passwordHash}
	err := tx.Create(&u).Error
	return u, mapErr(err)
}

func (d *DB) GetUserByEmail(ctx context.Context, email string) (model.User, error) {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	var u model.User
	err := tx.Where("email = ?", email).First(&u).Error
	return u, mapErr(err)
}

// VerifyEmailByGoogle runs on Google login. An unverified account may have been registered by
// someone else with this email, so its password and sessions are removed before the owner gets in.
func (d *DB) VerifyEmailByGoogle(ctx context.Context, userID int64) error {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	return mapErr(tx.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.User{}).Where("id = ? AND NOT email_verified", userID).
			Updates(map[string]any{"email_verified": true, "password_hash": ""})
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		return tx.Delete(&model.Session{}, "user_id = ?", userID).Error
	}))
}

func (d *DB) CreatePasswordReset(ctx context.Context, tokenHash string, userID int64, ttl time.Duration) error {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	return mapErr(tx.Create(&model.PasswordReset{TokenHash: tokenHash, UserID: userID, ExpiresAt: time.Now().Add(ttl)}).Error)
}

// ResetPassword uses up a reset token: sets the new password and logs the user out everywhere.
// ErrNotFound if the token is unknown, expired or already used.
func (d *DB) ResetPassword(ctx context.Context, tokenHash, passwordHash string) error {
	tx, cancel := d.ctx(ctx)
	defer cancel()
	return mapErr(tx.Transaction(func(tx *gorm.DB) error {
		var reset model.PasswordReset
		// DELETE ... RETURNING makes the token single use, even with two simultaneous requests.
		res := tx.Clauses(clause.Returning{}).Where("token_hash = ? AND expires_at > ?", tokenHash, time.Now()).Delete(&reset)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		err := tx.Model(&model.User{}).Where("id = ?", reset.UserID).
			Updates(map[string]any{"password_hash": passwordHash, "email_verified": true}).Error
		if err != nil {
			return err
		}
		if err := tx.Delete(&model.PasswordReset{}, "user_id = ?", reset.UserID).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Session{}, "user_id = ?", reset.UserID).Error
	}))
}
