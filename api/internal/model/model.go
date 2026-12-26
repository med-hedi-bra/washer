package model

import (
	"net/mail"
	"strings"
	"time"
)

type Status string

const (
	StatusAvailable    Status = "available"
	StatusInUse        Status = "in_use"
	StatusOutOfService Status = "out_of_service"
)

func (s Status) Valid() bool {
	switch s {
	case StatusAvailable, StatusInUse, StatusOutOfService:
		return true
	}
	return false
}

type MachineType string

const (
	TypeWasher MachineType = "washer"
	TypeDryer  MachineType = "dryer"
)

func (t MachineType) Valid() bool { return t == TypeWasher || t == TypeDryer }

// Laundromat is a store of washers and dryers (a laverie). GORM tables are created by AutoMigrate (see repository.Open).
type Laundromat struct {
	ID        int64     `json:"id" gorm:"primaryKey"`
	Name      string    `json:"name" gorm:"not null"`
	Address   string    `json:"address" gorm:"not null"`
	City      string    `json:"city" gorm:"not null"`
	CreatedAt time.Time `json:"created_at"`

	// Settings. The cycle is how long a scan keeps a machine in_use; the price is informational (no payments yet), in cents (EUR).
	CycleSeconds int `json:"cycle_seconds" gorm:"not null;default:10;check:cycle_seconds > 0"`
	PriceCents   int `json:"price_cents" gorm:"not null;default:0;check:price_cents >= 0"`

	// Owner (the user who created it). Nullable so laundromats created before logins existed still migrate;
	// they have no owner and nobody sees them.
	UserID *int64 `json:"-" gorm:"index"`

	Machines []Machine `json:"-" gorm:"constraint:OnDelete:CASCADE"`
}

type NewLaundromat struct {
	Name         string `json:"name"`
	Address      string `json:"address"`
	City         string `json:"city"`
	CycleSeconds int    `json:"cycle_seconds"`
	PriceCents   int    `json:"price_cents"`
}

const MaxCycleSeconds = 24 * 60 * 60

func (s *NewLaundromat) Validate() string {
	s.Name, s.Address, s.City = strings.TrimSpace(s.Name), strings.TrimSpace(s.Address), strings.TrimSpace(s.City)
	if s.Name == "" || s.Address == "" || s.City == "" {
		return "name, address and city are required"
	}
	if s.CycleSeconds < 1 || s.CycleSeconds > MaxCycleSeconds {
		return "cycle_seconds must be between 1 and 86400"
	}
	if s.PriceCents < 0 {
		return "price_cents must be 0 or more"
	}
	return ""
}

type Machine struct {
	ID              int64       `json:"id" gorm:"primaryKey"`
	LaundromatID    int64       `json:"laundromat_id" gorm:"not null;uniqueIndex:idx_laundromat_machine_name;index:idx_laundromat_status"`
	Name            string      `json:"name" gorm:"not null;uniqueIndex:idx_laundromat_machine_name"`
	Type            MachineType `json:"type" gorm:"not null;check:type IN ('washer','dryer')"`
	CapacityKg      *int        `json:"capacity_kg" gorm:"check:capacity_kg > 0"`
	Status          Status      `json:"status" gorm:"not null;index:idx_laundromat_status;check:status IN ('available','in_use','out_of_service')"`
	StatusUpdatedAt time.Time   `json:"status_updated_at"`
	InUseUntil      *time.Time  `json:"in_use_until"` // set by /start; the auto-release job frees the machine after it
	CreatedAt       time.Time   `json:"created_at"`

	// Secret in the machine's QR code: only who can scan it can start the machine. Never in JSON.
	// The database generates it, so AutoMigrate also gives one to machines that already exist.
	QRToken string `json:"-" gorm:"not null;default:gen_random_uuid()"`
	// After this the token cannot start the machine: the owner prints a new code. The default is the token's lifetime.
	QRExpiresAt time.Time `json:"qr_expires_at" gorm:"not null;default:now() + interval '90 days'"`

	Usages []Usage `json:"-" gorm:"constraint:OnDelete:CASCADE"`
}

type NewMachine struct {
	Name       string      `json:"name"`
	Type       MachineType `json:"type"`
	CapacityKg *int        `json:"capacity_kg"`
}

func (m *NewMachine) Validate() string {
	m.Name = strings.TrimSpace(m.Name)
	if m.Name == "" {
		return "name is required"
	}
	if !m.Type.Valid() {
		return "type must be 'washer' or 'dryer'"
	}
	if m.CapacityKg != nil && *m.CapacityKg <= 0 {
		return "capacity_kg must be positive"
	}
	return ""
}

// User is someone who signed up with email and password, or with Google (created on first login).
type User struct {
	ID        int64     `json:"id" gorm:"primaryKey"`
	Email     string    `json:"email" gorm:"not null;uniqueIndex"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`

	PasswordHash string `json:"-" gorm:"not null;default:''"` // bcrypt; empty = Google only
	// True once the user proved they own the email (Google login or password reset link).
	EmailVerified bool `json:"-" gorm:"not null;default:false"`
}

// PasswordReset is a pending "forgot password" link. Only a hash of the emailed token is stored.
type PasswordReset struct {
	TokenHash string    `gorm:"primaryKey"`
	UserID    int64     `gorm:"not null;index"`
	ExpiresAt time.Time `gorm:"not null"`
}

// Credentials is the body of register and login.
type Credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// NormalizeEmail makes "Bob@x.com " and "bob@x.com" the same account.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func (c *Credentials) Validate() string {
	c.Email = NormalizeEmail(c.Email)
	if a, err := mail.ParseAddress(c.Email); err != nil || a.Address != c.Email {
		return "invalid email"
	}
	return ValidatePassword(c.Password)
}

func ValidatePassword(p string) string {
	if len(p) < 8 || len(p) > 72 { // 72 bytes is the most bcrypt accepts
		return "password must be 8 to 72 characters"
	}
	return ""
}

// Session is a login: the random Token is what the UI sends as "Authorization: Bearer <token>".
type Session struct {
	Token     string    `gorm:"primaryKey"`
	UserID    int64     `gorm:"not null"`
	ExpiresAt time.Time `gorm:"not null"`
}

// Usage is one cycle: a machine started by a QR scan. Duration and price are copied from the
// laundromat settings at that moment, so changing the settings later does not rewrite history.
type Usage struct {
	ID              int64     `json:"id" gorm:"primaryKey"`
	MachineID       int64     `json:"machine_id" gorm:"not null;index"`
	LaundromatID    int64     `json:"laundromat_id" gorm:"not null;index:idx_usage_laundromat_started"`
	StartedAt       time.Time `json:"started_at" gorm:"not null;index:idx_usage_laundromat_started"`
	DurationSeconds int       `json:"duration_seconds" gorm:"not null"`
	PriceCents      int       `json:"price_cents" gorm:"not null"`

	MachineName string `json:"machine_name" gorm:"->;-:migration"` // read-only: filled by the history query (join), not a column
}
