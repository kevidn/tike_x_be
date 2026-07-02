package main

import (
	"log"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/joho/godotenv"
	"github.com/username/tike_x_be/internal/config"
	"github.com/username/tike_x_be/internal/database"
	"github.com/username/tike_x_be/internal/handlers"
)

func main() {
	// ── Load .env (dev only — production pakai env vars langsung) ────────────
	if err := godotenv.Load(); err != nil {
		log.Println("⚠️  .env file not found, reading from system environment")
	}

	// ── Configuration ────────────────────────────────────────────────────────
	cfg := config.Load()

	// ── Database ─────────────────────────────────────────────────────────────
	db, err := database.Connect(cfg.DB)
	if err != nil {
		log.Fatalf("❌ Failed to connect to database: %v", err)
	}

	// ── Fiber App ────────────────────────────────────────────────────────────
	app := fiber.New(fiber.Config{
		AppName:      "Tike-X API v1.0",
		ErrorHandler: customErrorHandler,
	})

	// Global middleware
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowHeaders: "Origin, Content-Type, Accept",
	}))
	app.Use(recover.New())
	app.Use(logger.New(logger.Config{
		Format: "[${time}] ${status} - ${latency} ${method} ${path}\n",
	}))

	// ── Handlers ─────────────────────────────────────────────────────────────
	ticketHandler := handlers.NewTicketHandler(db)
	seedHandler := handlers.NewSeedHandler(db)

	// ── Routes ───────────────────────────────────────────────────────────────
	api := app.Group("/api/v1")

	// Health check
	api.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok", "service": "tike-x"})
	})

	// DEV ONLY — seed test data
	api.Post("/seed", seedHandler.Seed)

	// Ticket routes
	tickets := api.Group("/tickets")
	tickets.Get("/", ticketHandler.GetTickets)         // GET  /api/v1/tickets
	tickets.Post("/:id/buy", ticketHandler.BuyTicket)    // POST /api/v1/tickets/:id/buy
	tickets.Post("/:id/return", ticketHandler.ReturnTicket) // POST /api/v1/tickets/:id/return

	// ── Start ────────────────────────────────────────────────────────────────
	log.Printf("🚀 Tike-X API listening on port %s", cfg.ServerPort)
	if err := app.Listen(":" + cfg.ServerPort); err != nil {
		log.Fatalf("❌ Server error: %v", err)
	}
}

// customErrorHandler returns a consistent JSON error envelope for all panics
// and unhandled Fiber errors.
func customErrorHandler(c *fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	if e, ok := err.(*fiber.Error); ok {
		code = e.Code
	}
	return c.Status(code).JSON(fiber.Map{
		"success": false,
		"error":   err.Error(),
	})
}
