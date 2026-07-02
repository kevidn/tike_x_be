package handlers

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/username/tike_x_be/internal/models"
	"gorm.io/gorm"
)

// SeedHandler provides a dev-only endpoint to create test fixtures.
type SeedHandler struct {
	db *gorm.DB
}

func NewSeedHandler(db *gorm.DB) *SeedHandler {
	return &SeedHandler{db: db}
}

// Seed godoc
//
//	POST /api/v1/seed
//
// Creates a demo User, Event, and one AVAILABLE Ticket.
// Returns the IDs you need for subsequent test calls.
func (h *SeedHandler) Seed(c *fiber.Ctx) error {
	// ── 1. User ──────────────────────────────────────────────────────────────
	user := models.User{
		Name:  "Demo User",
		Email: "demo@tikex.dev",
	}
	if err := user.SetPassword("password123"); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to hash password: "+err.Error())
	}

	// Upsert: skip if e-mail already exists.
	if err := h.db.Where(models.User{Email: user.Email}).
		FirstOrCreate(&user).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "seed user failed: "+err.Error())
	}

	// ── 2. Event ─────────────────────────────────────────────────────────────
	// Event is 30 days in the future so the return window is fully open.
	eventTime := time.Now().UTC().Add(30 * 24 * time.Hour)
	event := models.Event{
		Name:        "Tike-X Live Concert",
		Venue:       "Jakarta International Stadium",
		Description: "A demo event for API testing.",
		EventTime:   eventTime,
		BasePrice:   500_000, // IDR 500,000
		TotalSeats:  100,
	}
	if err := h.db.Where(models.Event{Name: event.Name}).
		FirstOrCreate(&event).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "seed event failed: "+err.Error())
	}

	// ── 3. Ticket ────────────────────────────────────────────────────────────
	// Create exactly one SOLD ticket owned by the demo user (so we can test
	// the return flow), and one AVAILABLE ticket (so we can test buying).
	soldTicket := models.Ticket{
		EventID:       event.ID,
		OwnerID:       &user.ID,
		SeatNumber:    "A1",
		SeatClass:     "VIP",
		OriginalPrice: event.BasePrice,
		CurrentPrice:  event.BasePrice,
		Status:        models.TicketStatusSold,
		Market:        models.MarketPrimary,
	}
	now := time.Now().UTC()
	soldTicket.PurchasedAt = &now

	if err := h.db.Where(models.Ticket{EventID: event.ID, SeatNumber: "A1"}).
		FirstOrCreate(&soldTicket).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "seed sold-ticket failed: "+err.Error())
	}

	availableTicket := models.Ticket{
		EventID:       event.ID,
		SeatNumber:    "B1",
		SeatClass:     "REGULAR",
		OriginalPrice: event.BasePrice,
		CurrentPrice:  event.BasePrice,
		Status:        models.TicketStatusAvailable,
		Market:        models.MarketPrimary,
	}
	if err := h.db.Where(models.Ticket{EventID: event.ID, SeatNumber: "B1"}).
		FirstOrCreate(&availableTicket).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "seed available-ticket failed: "+err.Error())
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"message": "Seed data created. Save these IDs for your test commands.",
		"data": fiber.Map{
			"user_id":            user.ID,
			"event_id":           event.ID,
			"sold_ticket_id":     soldTicket.ID,    // use this for /return
			"available_ticket_id": availableTicket.ID, // use this for /buy race-condition test
		},
	})
}
