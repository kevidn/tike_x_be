// Package database provides the PostgreSQL connection and auto-migration
// bootstrap for Tike-X.
package database

import (
	"fmt"
	"log"

	"github.com/username/tike_x_be/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Config holds the required PostgreSQL connection parameters.
// Populate this from environment variables (see config package).
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	DBName   string
	SSLMode  string
	TimeZone string
}

// DSN builds the PostgreSQL connection string from the config.
func (c Config) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s TimeZone=%s",
		c.Host, c.Port, c.User, c.Password, c.DBName, c.SSLMode, c.TimeZone,
	)
}

// Connect opens a GORM database connection and runs auto-migrations.
//
// The GORM logger is set to Warn level in production; switch to Info
// during development to see all generated SQL.
func Connect(cfg Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DSN()), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("database: failed to connect: %w", err)
	}

	// Auto-migrate all models.  Order matters — parent tables first.
	if err := db.AutoMigrate(
		&models.User{},
		&models.Event{},
		&models.Ticket{},
	); err != nil {
		return nil, fmt.Errorf("database: auto-migration failed: %w", err)
	}

	log.Println("✅ Database connected and migrated successfully")
	return db, nil
}
