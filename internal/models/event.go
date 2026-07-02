package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Event represents a concert/show/sports event that has tickets.
type Event struct {
	ID          uuid.UUID      `gorm:"type:uuid;primaryKey"        json:"id"`
	Name        string         `gorm:"type:varchar(255);not null"  json:"name"`
	Venue       string         `gorm:"type:varchar(255);not null"  json:"venue"`
	Description string         `gorm:"type:text"                   json:"description"`
	EventTime   time.Time      `gorm:"not null"                    json:"event_time"`
	BasePrice   float64        `gorm:"type:decimal(12,2);not null" json:"base_price"`
	TotalSeats  int            `gorm:"not null;default:0"          json:"total_seats"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index"                       json:"-"`

	// Associations
	Tickets []Ticket `gorm:"foreignKey:EventID" json:"tickets,omitempty"`
}

// BeforeCreate generates a UUID before inserting a new Event record.
func (e *Event) BeforeCreate(tx *gorm.DB) error {
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
	}
	return nil
}
