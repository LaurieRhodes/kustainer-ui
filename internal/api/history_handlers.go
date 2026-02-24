package api

import (
	"kustainer-ui/internal/history"

	"github.com/gofiber/fiber/v2"
)

// ListHistory returns query history entries with optional filters.
func (h *Handler) ListHistory(c *fiber.Ctx) error {
	if h.History == nil {
		return c.JSON([]history.Entry{})
	}

	limit := c.QueryInt("limit", 50)
	connID := c.Query("connection_id")
	database := c.Query("database")
	status := c.Query("status")

	entries := h.History.List(limit, connID, database, status)
	if entries == nil {
		return c.JSON([]history.Entry{})
	}

	return c.JSON(entries)
}

// ClearHistory removes all query history.
func (h *Handler) ClearHistory(c *fiber.Ctx) error {
	if h.History == nil {
		return c.Status(500).JSON(fiber.Map{"error": "History not initialized"})
	}

	h.History.Clear()
	return c.JSON(fiber.Map{"cleared": true})
}
