package api

import (
	"github.com/gofiber/fiber/v2"
	"kustainer-ui/internal/queries"
)

// ListQueries returns saved queries, optionally filtered by folder.
func (h *Handler) ListQueries(c *fiber.Ctx) error {
	if h.Queries == nil {
		return c.JSON([]queries.SavedQuery{})
	}

	folder := c.Query("folder")
	list := h.Queries.List(folder)
	if list == nil {
		return c.JSON([]queries.SavedQuery{})
	}
	return c.JSON(list)
}

// CreateQuery saves a new query.
func (h *Handler) CreateQuery(c *fiber.Ctx) error {
	if h.Queries == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Query store not initialized"})
	}

	var q queries.SavedQuery
	if err := c.BodyParser(&q); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
	}
	if q.Name == "" || q.Query == "" {
		return c.Status(400).JSON(fiber.Map{"error": "Name and query are required"})
	}

	created := h.Queries.Create(q)
	return c.Status(201).JSON(created)
}

// UpdateQuery modifies an existing saved query.
func (h *Handler) UpdateQuery(c *fiber.Ctx) error {
	if h.Queries == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Query store not initialized"})
	}

	id := c.Params("id")
	var q queries.SavedQuery
	if err := c.BodyParser(&q); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
	}

	updated, ok := h.Queries.Update(id, q)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Query not found"})
	}
	return c.JSON(updated)
}

// DeleteQuery removes a saved query.
func (h *Handler) DeleteQuery(c *fiber.Ctx) error {
	if h.Queries == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Query store not initialized"})
	}

	id := c.Params("id")
	if !h.Queries.Delete(id) {
		return c.Status(404).JSON(fiber.Map{"error": "Query not found"})
	}
	return c.JSON(fiber.Map{"deleted": true})
}

// ListQueryFolders returns distinct folder names.
func (h *Handler) ListQueryFolders(c *fiber.Ctx) error {
	if h.Queries == nil {
		return c.JSON([]string{})
	}
	return c.JSON(h.Queries.Folders())
}
