package model

import (
	"encoding/base64"
	"net/mail"
	"net/url"
	"regexp"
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

	Usages            []Usage            `json:"-" gorm:"constraint:OnDelete:CASCADE"`
	PushSubscriptions []PushSubscription `json:"-" gorm:"constraint:OnDelete:CASCADE"`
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

// PushSubscription is who to notify when a machine's running cycle ends: a browser (Web Push) or a
// phone number (SMS). One per machine: the first who asks gets it. The row is deleted when the cycle is over.
type PushSubscription struct {
	MachineID int64  `json:"-" gorm:"primaryKey;autoIncrement:false"`
	Endpoint  string `json:"endpoint" gorm:"not null"`
	P256dh    string `json:"p256dh" gorm:"not null"` // the browser's keys, to encrypt the message
	Auth      string `json:"auth" gorm:"not null"`
	Phone     string `json:"-" gorm:"not null;default:''"` // set for SMS, the fields above are then empty

	MachineName string `json:"-" gorm:"->;-:migration"` // not a column: filled on release for the message
}

// SMSLog is one SMS asked for, kept a day to limit how many can be sent. The number is only stored hashed.
type SMSLog struct {
	ID        int64     `gorm:"primaryKey"`
	PhoneHash string    `gorm:"not null;index"`
	CreatedAt time.Time `gorm:"not null;index"`
}

var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`) // international format (E.164)

// NormalizePhone removes the usual separators: "+33 6 12-34.56 78" -> "+33612345678".
func NormalizePhone(phone string) (string, bool) {
	phone = strings.NewReplacer(" ", "", "-", "", ".", "").Replace(phone)
	return phone, phonePattern.MatchString(phone)
}

// The API posts to the endpoint a customer sends, so only the browsers' push services are accepted.
var pushHosts = []string{"fcm.googleapis.com", ".push.services.mozilla.com", ".push.apple.com", ".notify.windows.com"}

func isPushEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || len(endpoint) > 2000 {
		return false
	}
	for _, h := range pushHosts {
		// A leading dot means "any subdomain of".
		if u.Host == h || (strings.HasPrefix(h, ".") && strings.HasSuffix(u.Host, h)) {
			return true
		}
	}
	return false
}

// isKey reports whether s is n bytes in unpadded base64url, the way browsers send their keys.
func isKey(s string, n int) bool {
	b, err := base64.RawURLEncoding.DecodeString(s)
	return err == nil && len(b) == n
}

func (p *PushSubscription) Validate() string {
	if !isPushEndpoint(p.Endpoint) {
		return "endpoint is not a supported push service"
	}
	if !isKey(p.P256dh, 65) || !isKey(p.Auth, 16) {
		return "invalid subscription keys"
	}
	return ""
}
