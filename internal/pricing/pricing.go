// Package pricing provides helpers for Tike-X dynamic ticket pricing logic.
//
// # Dynamic Price Decay (Return Refund)
//
// When a user returns a purchased ticket the system refunds a percentage of the
// OriginalPrice.  The refund percentage decays linearly over the period between
// the ticket purchase time and the event time:
//
//	purchaseTime  ──────────────────────────────►  eventTime
//	     80 %                                          50 %
//
// Formula:
//
//	elapsed   = now - purchaseTime         (how long the owner has held the ticket)
//	total     = eventTime - purchaseTime   (total holding window)
//	ratio     = elapsed / total            (0.0 … 1.0)
//	pct       = 80% - ratio * (80% - 50%) = 80% - ratio * 30%
//
// The returned value is clamped to [50%, 80%].
// Returns are blocked within 24 hours of the event (H-1 rule).
//
// # Secondary Market Premium
//
// Returned tickets are relisted by the system at a premium calculated from
// OriginalPrice.  The premium rises linearly as the event approaches:
//
//	> 7 days  → 120 %   (base premium, low urgency)
//	< 1 day   → 150 %   (max premium, high urgency)
//
// Formula:
//
//	daysLeft  = (eventTime - now).Hours() / 24
//	premiumPct = clamp(120 + (7-daysLeft)/7 * 30, 120, 150)
package pricing

import (
	"errors"
	"math"
	"time"
)

// Sentinel errors returned by the pricing helpers.
var (
	// ErrReturnWindowClosed is returned when a return is attempted within H-1
	// (less than 24 hours before the event).
	ErrReturnWindowClosed = errors.New(
		"returns are not allowed within 24 hours of the event",
	)

	// ErrEventAlreadyStarted is returned when the event time is in the past.
	ErrEventAlreadyStarted = errors.New(
		"the event has already started; returns are not allowed",
	)
)

const (
	maxRefundPct float64 = 0.80 // 80 % — refund at the moment of purchase
	minRefundPct float64 = 0.50 // 50 % — refund just before the return window closes

	minPremiumPct float64 = 1.20 // 120 % of original price (low urgency)
	maxPremiumPct float64 = 1.50 // 150 % of original price (high urgency)

	returnBlockWindow = 24 * time.Hour // H-1 rule
	premiumRefWindow  = 7 * 24 * time.Hour // 7-day urgency window for premium
)

// RefundResult holds the outcome of a refund calculation.
type RefundResult struct {
	RefundAmount  float64 // absolute amount to credit back to the user
	RefundPercent float64 // percentage applied (50–80)
}

// CalculateRefund computes the dynamic refund for a returned ticket.
//
// Parameters:
//   - originalPrice  : price paid when the ticket was first purchased
//   - purchasedAt    : timestamp when the ticket was bought
//   - eventTime      : time the event starts
//   - now            : current wall-clock time (pass time.Now() in production)
//
// Returns ErrEventAlreadyStarted if now >= eventTime.
// Returns ErrReturnWindowClosed  if now > eventTime - 24h.
func CalculateRefund(
	originalPrice float64,
	purchasedAt time.Time,
	eventTime time.Time,
	now time.Time,
) (RefundResult, error) {

	// Guard: event already started
	if !now.Before(eventTime) {
		return RefundResult{}, ErrEventAlreadyStarted
	}

	// Guard: H-1 block
	timeUntilEvent := eventTime.Sub(now)
	if timeUntilEvent <= returnBlockWindow {
		return RefundResult{}, ErrReturnWindowClosed
	}

	// Total holding window (purchase → event).
	// We use eventTime as the upper bound so that someone who bought the
	// ticket just before the H-1 cutoff would get the minimum refund.
	totalWindow := eventTime.Sub(purchasedAt).Seconds()

	var ratio float64
	if totalWindow <= 0 {
		// Edge case: ticket was purchased at or after event time (shouldn't happen).
		ratio = 1.0
	} else {
		elapsed := now.Sub(purchasedAt).Seconds()
		ratio = math.Min(math.Max(elapsed/totalWindow, 0), 1)
	}

	// Linear decay: 80% → 50%
	pct := maxRefundPct - ratio*(maxRefundPct-minRefundPct)
	pct = math.Min(math.Max(pct, minRefundPct), maxRefundPct)

	refundAmount := math.Round(originalPrice*pct*100) / 100 // round to 2 d.p.

	return RefundResult{
		RefundAmount:  refundAmount,
		RefundPercent: math.Round(pct*10000) / 100, // e.g. 72.50
	}, nil
}

// CalculateSecondaryPrice computes the relisting price for a returned ticket
// on the automated secondary market.
//
// Parameters:
//   - originalPrice : the price the ticket was originally sold for
//   - eventTime     : time the event starts
//   - now           : current wall-clock time
//
// The premium rises linearly from 120 % to 150 % as the event approaches within
// the 7-day urgency window.  Beyond 7 days the price is always 120 %.
func CalculateSecondaryPrice(
	originalPrice float64,
	eventTime time.Time,
	now time.Time,
) float64 {
	timeUntilEvent := eventTime.Sub(now)

	// Days remaining as a float.
	daysLeft := timeUntilEvent.Hours() / 24

	var premiumPct float64

	switch {
	case daysLeft >= 7:
		// Far from the event — base premium.
		premiumPct = minPremiumPct

	case daysLeft <= 0:
		// Event started or passed — cap at maximum (shouldn't normally occur).
		premiumPct = maxPremiumPct

	default:
		// Linear interpolation between 120 % and 150 % over 7 days.
		// As daysLeft → 0, premiumPct → 150 %.
		// As daysLeft → 7, premiumPct → 120 %.
		urgencyFactor := (7 - daysLeft) / 7                           // 0 → 1
		premiumPct = minPremiumPct + urgencyFactor*(maxPremiumPct-minPremiumPct)
	}

	// Clamp to [120 %, 150 %] and round to 2 decimal places.
	premiumPct = math.Min(math.Max(premiumPct, minPremiumPct), maxPremiumPct)
	secondaryPrice := math.Round(originalPrice*premiumPct*100) / 100

	return secondaryPrice
}
