// Package pricing_test contains unit tests for the dynamic pricing helpers.
package pricing_test

import (
	"testing"
	"time"

	"github.com/username/tike_x_be/internal/pricing"
)

// ── CalculateRefund ──────────────────────────────────────────────────────────

func TestCalculateRefund_EarlyReturn_ShouldBeNear80Pct(t *testing.T) {
	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	purchasedAt := now.Add(-1 * time.Hour)              // bought 1 hour ago
	eventTime := now.Add(30 * 24 * time.Hour)            // event in 30 days
	originalPrice := 100.0

	res, err := pricing.CalculateRefund(originalPrice, purchasedAt, eventTime, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.RefundPercent < 79 || res.RefundPercent > 80 {
		t.Errorf("expected ~80%% refund for early return, got %.2f%%", res.RefundPercent)
	}
}

func TestCalculateRefund_LateReturn_ShouldBeNear50Pct(t *testing.T) {
	eventTime := time.Date(2025, 6, 1, 20, 0, 0, 0, time.UTC)
	purchasedAt := eventTime.Add(-30 * 24 * time.Hour)  // bought 30 days before
	// Return just at the edge of the H-1 window (25 hours before event)
	now := eventTime.Add(-25 * time.Hour)

	res, err := pricing.CalculateRefund(100.0, purchasedAt, eventTime, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.RefundPercent < 50 || res.RefundPercent > 53 {
		t.Errorf("expected ~50%% refund for late return, got %.2f%%", res.RefundPercent)
	}
}

func TestCalculateRefund_BlockedWithin24h(t *testing.T) {
	eventTime := time.Date(2025, 6, 1, 20, 0, 0, 0, time.UTC)
	purchasedAt := eventTime.Add(-10 * 24 * time.Hour)
	now := eventTime.Add(-12 * time.Hour) // inside H-1

	_, err := pricing.CalculateRefund(100.0, purchasedAt, eventTime, now)
	if err != pricing.ErrReturnWindowClosed {
		t.Errorf("expected ErrReturnWindowClosed, got %v", err)
	}
}

func TestCalculateRefund_EventAlreadyStarted(t *testing.T) {
	eventTime := time.Date(2025, 6, 1, 20, 0, 0, 0, time.UTC)
	purchasedAt := eventTime.Add(-5 * 24 * time.Hour)
	now := eventTime.Add(1 * time.Hour) // after event started

	_, err := pricing.CalculateRefund(100.0, purchasedAt, eventTime, now)
	if err != pricing.ErrEventAlreadyStarted {
		t.Errorf("expected ErrEventAlreadyStarted, got %v", err)
	}
}

// ── CalculateSecondaryPrice ──────────────────────────────────────────────────

func TestCalculateSecondaryPrice_MoreThan7Days_ShouldBe120Pct(t *testing.T) {
	eventTime := time.Date(2025, 6, 1, 20, 0, 0, 0, time.UTC)
	now := eventTime.Add(-10 * 24 * time.Hour) // 10 days out

	price := pricing.CalculateSecondaryPrice(100.0, eventTime, now)
	if price != 120.0 {
		t.Errorf("expected 120.00, got %.2f", price)
	}
}

func TestCalculateSecondaryPrice_Within7Days_ShouldBeAbove120(t *testing.T) {
	eventTime := time.Date(2025, 6, 1, 20, 0, 0, 0, time.UTC)
	now := eventTime.Add(-3 * 24 * time.Hour) // 3 days out

	price := pricing.CalculateSecondaryPrice(100.0, eventTime, now)
	if price <= 120.0 || price > 150.0 {
		t.Errorf("expected price between 120 and 150, got %.2f", price)
	}
}

func TestCalculateSecondaryPrice_Max150Pct(t *testing.T) {
	eventTime := time.Date(2025, 6, 1, 20, 0, 0, 0, time.UTC)

	// Trigger the daysLeft <= 0 branch by passing now == eventTime.
	// The linear formula returns exactly 150.00 in this case.
	now := eventTime

	price := pricing.CalculateSecondaryPrice(100.0, eventTime, now)
	if price != 150.0 {
		t.Errorf("expected 150.00 at max premium (daysLeft=0), got %.2f", price)
	}
}

func TestCalculateSecondaryPrice_VeryCloseToEvent_ShouldBeNear150(t *testing.T) {
	eventTime := time.Date(2025, 6, 1, 20, 0, 0, 0, time.UTC)
	now := eventTime.Add(-1 * time.Hour) // 1 hour out — near maximum

	price := pricing.CalculateSecondaryPrice(100.0, eventTime, now)
	// 1h before event: daysLeft ≈ 0.042, urgencyFactor ≈ 0.994 → premium ≈ 149.82
	if price < 149.0 || price > 150.0 {
		t.Errorf("expected price close to 150.00 (1h before event), got %.2f", price)
	}
}
