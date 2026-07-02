package handlers

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/username/tike_x_be/internal/models"
	"github.com/username/tike_x_be/internal/pricing"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TicketHandler handles all ticket lifecycle operations.
type TicketHandler struct {
	db *gorm.DB
}

func NewTicketHandler(db *gorm.DB) *TicketHandler {
	return &TicketHandler{db: db}
}

// ── Request / Response DTOs ──────────────────────────────────────────────────

type ReturnTicketRequest struct {
	UserID string `json:"user_id"` // UUID of the owner requesting the return
}

type BuyTicketRequest struct {
	UserID string `json:"user_id"` // UUID of the buyer
}

// ── ReturnTicket ─────────────────────────────────────────────────────────────

// ReturnTicket godoc
//
//	POST /api/v1/tickets/:id/return
//
// Validates ownership, applies dynamic price-decay refund, credits the user,
// sets ticket status to RETURNED, and relists it on the secondary market.
//
// Error responses:
//   - 400 Bad Request  — invalid IDs or pricing guard (H-1 / event started)
//   - 403 Forbidden    — user does not own the ticket
//   - 404 Not Found    — ticket not found
//   - 409 Conflict     — ticket is not in SOLD state
func (h *TicketHandler) ReturnTicket(c *fiber.Ctx) error {
	// Parse ticket ID from URL.
	ticketID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid ticket id")
	}

	// Parse request body.
	var req ReturnTicketRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	userID, err := uuid.Parse(req.UserID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid user_id")
	}

	// ── Begin transaction ────────────────────────────────────────────────────
	var result fiber.Map

	txErr := h.db.Transaction(func(tx *gorm.DB) error {
		// Load ticket with its event (need EventTime for pricing).
		var ticket models.Ticket
		if err := tx.Preload("Event").First(&ticket, "id = ?", ticketID).Error; err != nil {
			return fiber.NewError(fiber.StatusNotFound, "ticket not found")
		}

		// Must be SOLD to be eligible for return.
		if ticket.Status != models.TicketStatusSold {
			return fiber.NewError(fiber.StatusConflict,
				"ticket is not in SOLD status (current: "+string(ticket.Status)+")")
		}

		// Ownership check.
		if ticket.OwnerID == nil || *ticket.OwnerID != userID {
			return fiber.NewError(fiber.StatusForbidden,
				"you do not own this ticket")
		}

		if ticket.Event == nil {
			return fiber.NewError(fiber.StatusInternalServerError, "event data missing")
		}

		// ── Dynamic price-decay refund calculation ───────────────────────────
		now := time.Now().UTC()
		purchasedAt := time.Now().UTC().Add(-15 * 24 * time.Hour) // fallback
		if ticket.PurchasedAt != nil {
			purchasedAt = *ticket.PurchasedAt
		}

		refundResult, err := pricing.CalculateRefund(
			ticket.OriginalPrice,
			purchasedAt,
			ticket.Event.EventTime,
			now,
		)
		if err != nil {
			// Surface H-1 / event-started guards as 400.
			return fiber.NewError(fiber.StatusBadRequest, err.Error())
		}

		// ── Secondary market price ───────────────────────────────────────────
		secondaryPrice := pricing.CalculateSecondaryPrice(
			ticket.OriginalPrice,
			ticket.Event.EventTime,
			now,
		)

		// ── Update ticket ────────────────────────────────────────────────────
		returnedAt := now
		updates := map[string]interface{}{
			"status":        models.TicketStatusReturned,
			"market":        models.MarketSecondary,
			"owner_id":      nil, // system re-owns the ticket
			"current_price": secondaryPrice,
			"refund_amount": refundResult.RefundAmount,
			"returned_at":   &returnedAt,
		}
		if err := tx.Model(&ticket).Updates(updates).Error; err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to update ticket: "+err.Error())
		}

		// ── Credit refund to user's balance ─────────────────────────────────
		if err := tx.Model(&models.User{}).
			Where("id = ?", userID).
			UpdateColumn("balance", gorm.Expr("balance + ?", refundResult.RefundAmount)).
			Error; err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to credit refund: "+err.Error())
		}

		result = fiber.Map{
			"ticket_id":            ticket.ID,
			"original_price":       ticket.OriginalPrice,
			"refund_percent":       refundResult.RefundPercent,
			"refund_amount":        refundResult.RefundAmount,
			"secondary_list_price": secondaryPrice,
			"returned_at":          returnedAt,
		}
		return nil
	})

	if txErr != nil {
		return txErr
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Ticket returned. Refund credited to your balance.",
		"data":    result,
	})
}

// ── BuyTicket ────────────────────────────────────────────────────────────────

// BuyTicket godoc
//
//	POST /api/v1/tickets/:id/buy
//
// Implements PESSIMISTIC LOCKING via SELECT ... FOR UPDATE.
// The first concurrent request locks and claims the ticket row.
// All subsequent concurrent requests for the same ticket ID receive 409 Conflict
// immediately (no busy-wait).
//
// Error responses:
//   - 400 Bad Request  — invalid IDs
//   - 404 Not Found    — ticket not found
//   - 409 Conflict     — ticket already taken (race condition caught)
func (h *TicketHandler) BuyTicket(c *fiber.Ctx) error {
	// Parse ticket ID from URL.
	ticketID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid ticket id")
	}

	// Parse request body.
	var req BuyTicketRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	buyerID, err := uuid.Parse(req.UserID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid user_id")
	}

	// ── Begin transaction ────────────────────────────────────────────────────
	var purchasedTicket models.Ticket

	txErr := h.db.Transaction(func(tx *gorm.DB) error {
		// ================================================================
		// PESSIMISTIC LOCKING — SELECT ... FOR UPDATE  (GORM v2 syntax)
		//
		// clause.Locking{Strength: "UPDATE"} appends FOR UPDATE to the SQL.
		// PostgreSQL locks the row exclusively for this transaction.
		// Concurrent requests on the SAME ticket ID will BLOCK here until
		// this transaction commits (ticket → SOLD) or rolls back.
		// The waiting request then re-reads the row, finds status=SOLD,
		// gets ErrRecordNotFound from the WHERE filter, and returns 409.
		// ================================================================
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND (status = ? OR status = ?)",
				ticketID,
				models.TicketStatusAvailable,
				models.TicketStatusReturned,
			).
			First(&purchasedTicket).Error; err != nil {
			// GORM v2 wraps ErrRecordNotFound, so we MUST use errors.Is().
			// err == gorm.ErrRecordNotFound is a GORM v1 pattern and always
			// returns false in v2, causing an accidental 500.
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fiber.NewError(fiber.StatusConflict,
					"ticket is no longer available — already taken by someone else")
			}
			return fiber.NewError(fiber.StatusInternalServerError, "db error: "+err.Error())
		}

		// Belt-and-suspenders: double-check after acquiring the lock.
		if purchasedTicket.Status != models.TicketStatusAvailable &&
			purchasedTicket.Status != models.TicketStatusReturned {
			return fiber.NewError(fiber.StatusConflict,
				"ticket is no longer available (status: "+string(purchasedTicket.Status)+")")
		}

		// ── Mark ticket as SOLD ──────────────────────────────────────────
		now := time.Now().UTC()
		updates := map[string]interface{}{
			"status":       models.TicketStatusSold,
			"market":       models.MarketPrimary,
			"owner_id":     buyerID,
			"purchased_at": &now,
		}
		if err := tx.Model(&purchasedTicket).Updates(updates).Error; err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to claim ticket: "+err.Error())
		}

		// NOTE: Balance deduction is intentionally omitted here for the
		// concurrency demo. In production you would add:
		//   tx.Model(&User{}).Where("id=? AND balance>=?", buyerID, price).
		//   UpdateColumn("balance", gorm.Expr("balance - ?", price))
		// with a RowsAffected==0 check returning 402 PaymentRequired.

		return nil
	})

	if txErr != nil {
		return txErr
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Ticket purchased successfully!",
		"data": fiber.Map{
			"ticket_id":    purchasedTicket.ID,
			"seat_number":  purchasedTicket.SeatNumber,
			"seat_class":   purchasedTicket.SeatClass,
			"price_paid":   purchasedTicket.CurrentPrice,
			"owner_id":     buyerID,
			"purchased_at": time.Now().UTC(),
		},
	})
}

// GetTickets godoc
//
//	GET /api/v1/tickets?event_id=<uuid>&status=<status>
//
// Lists tickets. Optionally filter by event_id and/or status.
func (h *TicketHandler) GetTickets(c *fiber.Ctx) error {
	query := h.db.Preload("Event")

	if eventID := c.Query("event_id"); eventID != "" {
		query = query.Where("event_id = ?", eventID)
	}
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	var tickets []models.Ticket
	if err := query.Find(&tickets).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to list tickets: "+err.Error())
	}

	return c.JSON(fiber.Map{
		"success": true,
		"count":   len(tickets),
		"data":    tickets,
	})
}
