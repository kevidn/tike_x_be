package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TicketStatus defines the lifecycle state of a ticket.
type TicketStatus string

const (
	// TicketStatusAvailable — ticket is in the primary market, ready to be bought.
	TicketStatusAvailable TicketStatus = "AVAILABLE"

	// TicketStatusSold — ticket has been purchased by a user.
	TicketStatusSold TicketStatus = "SOLD"

	// TicketStatusReturned — ticket was returned by the owner and is now relisted
	// on the automated secondary market at a premium price.
	TicketStatusReturned TicketStatus = "RETURNED"

	// TicketStatusExpired — event has passed; ticket can no longer be transacted.
	TicketStatusExpired TicketStatus = "EXPIRED"
)

// TicketMarket distinguishes between primary and secondary market listings.
type TicketMarket string

const (
	MarketPrimary   TicketMarket = "PRIMARY"
	MarketSecondary TicketMarket = "SECONDARY"
)

// Ticket represents a single seat for an Event.
//
// Price lifecycle:
//
//	PRIMARY purchase  → price == Event.BasePrice
//	RETURNED          → status set to RETURNED; system calculates refund (50–80 %)
//	SECONDARY listing → CurrentPrice = 120–150 % of OriginalPrice (set by the system)
type Ticket struct {
	ID uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`

	// --- Relationships ---
	EventID uuid.UUID `gorm:"type:uuid;not null;index" json:"event_id"`
	Event   *Event    `gorm:"foreignKey:EventID"       json:"event,omitempty"`

	// OwnerID is null when the ticket is AVAILABLE or RETURNED (system-owned).
	OwnerID *uuid.UUID `gorm:"type:uuid;index"                          json:"owner_id"`
	Owner   *User      `gorm:"foreignKey:OwnerID;constraint:OnDelete:SET NULL,OnUpdate:CASCADE" json:"owner,omitempty"`

	// --- Seat info ---
	SeatNumber string `gorm:"type:varchar(20);not null" json:"seat_number"`
	SeatClass  string `gorm:"type:varchar(50)"          json:"seat_class"` // e.g. "VIP", "REGULAR"

	// --- Pricing ---
	// OriginalPrice is the price at which the ticket was first sold (= Event.BasePrice at purchase time).
	OriginalPrice float64 `gorm:"type:decimal(12,2);not null" json:"original_price"`

	// CurrentPrice is the price a buyer must pay right now.
	//   PRIMARY  → equals OriginalPrice
	//   RETURNED → set to secondary market premium (120–150 % of OriginalPrice)
	CurrentPrice float64 `gorm:"type:decimal(12,2);not null" json:"current_price"`

	// RefundAmount is populated when a ticket is returned; it records how much
	// the system credited back to the previous owner.
	RefundAmount *float64 `gorm:"type:decimal(12,2)" json:"refund_amount,omitempty"`

	// --- Status & Market ---
	Status TicketStatus `gorm:"type:varchar(20);not null;default:'AVAILABLE';index" json:"status"`
	Market TicketMarket `gorm:"type:varchar(20);not null;default:'PRIMARY'"         json:"market"`

	// --- Timestamps ---
	PurchasedAt *time.Time `json:"purchased_at,omitempty"`
	ReturnedAt  *time.Time `json:"returned_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// BeforeCreate generates a UUID before inserting a new Ticket record.
func (t *Ticket) BeforeCreate(tx *gorm.DB) error {
	if t.ID == uuid.Nil {
		t.ID = uuid.New()
	}
	return nil
}
