package model

import (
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

	// Owner (the user who created it). Nullable so laundromats created before logins existed still migrate;
	// they have no owner and nobody sees them.
	UserID *int64 `json:"-" gorm:"index"`

	Machines []Machine `json:"-" gorm:"constraint:OnDelete:CASCADE"`
}

type NewLaundromat struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	City    string `json:"city"`
}

func (s *NewLaundromat) Validate() string {
	s.Name, s.Address, s.City = strings.TrimSpace(s.Name), strings.TrimSpace(s.Address), strings.TrimSpace(s.City)
	if s.Name == "" || s.Address == "" || s.City == "" {
		return "name, address and city are required"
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

// User is someone who signed in with Google (created on first login).
type User struct {
	ID        int64     `json:"id" gorm:"primaryKey"`
	Email     string    `json:"email" gorm:"not null;uniqueIndex"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// Session is a login: the random Token is what the UI sends as "Authorization: Bearer <token>".
type Session struct {
	Token     string    `gorm:"primaryKey"`
	UserID    int64     `gorm:"not null"`
	ExpiresAt time.Time `gorm:"not null"`
}
