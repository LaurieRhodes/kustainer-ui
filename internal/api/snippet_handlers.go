package api

import (
	"github.com/gofiber/fiber/v2"
	"kustainer-ui/internal/snippets"
)

// ListSnippets returns snippets, optionally filtered by connection_type and folder.
func (h *Handler) ListSnippets(c *fiber.Ctx) error {
	if h.Snippets == nil {
		return c.JSON([]snippets.Snippet{})
	}

	connType := c.Query("connection_type")
	folder := c.Query("folder")
	list := h.Snippets.List(connType, folder)
	if list == nil {
		return c.JSON([]snippets.Snippet{})
	}
	return c.JSON(list)
}

// CreateSnippet saves a new snippet.
func (h *Handler) CreateSnippet(c *fiber.Ctx) error {
	if h.Snippets == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Snippet store not initialized"})
	}

	var sn snippets.Snippet
	if err := c.BodyParser(&sn); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
	}
	if sn.Name == "" || sn.Query == "" {
		return c.Status(400).JSON(fiber.Map{"error": "Name and query are required"})
	}

	created := h.Snippets.Create(sn)
	return c.Status(201).JSON(created)
}

// GetSnippet returns a single snippet by ID.
func (h *Handler) GetSnippet(c *fiber.Ctx) error {
	if h.Snippets == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Snippet store not initialized"})
	}

	id := c.Params("id")
	sn, ok := h.Snippets.Get(id)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Snippet not found"})
	}
	return c.JSON(sn)
}

// UpdateSnippet modifies an existing snippet.
func (h *Handler) UpdateSnippet(c *fiber.Ctx) error {
	if h.Snippets == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Snippet store not initialized"})
	}

	id := c.Params("id")
	var sn snippets.Snippet
	if err := c.BodyParser(&sn); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
	}

	updated, ok := h.Snippets.Update(id, sn)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Snippet not found"})
	}
	return c.JSON(updated)
}

// DeleteSnippet removes a snippet.
func (h *Handler) DeleteSnippet(c *fiber.Ctx) error {
	if h.Snippets == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Snippet store not initialized"})
	}

	id := c.Params("id")
	if !h.Snippets.Delete(id) {
		return c.Status(404).JSON(fiber.Map{"error": "Snippet not found"})
	}
	return c.JSON(fiber.Map{"deleted": true})
}

// ListSnippetFolders returns distinct folder names.
func (h *Handler) ListSnippetFolders(c *fiber.Ctx) error {
	if h.Snippets == nil {
		return c.JSON([]string{})
	}
	return c.JSON(h.Snippets.Folders())
}

// ListSnippetTags returns distinct tags.
func (h *Handler) ListSnippetTags(c *fiber.Ctx) error {
	if h.Snippets == nil {
		return c.JSON([]string{})
	}
	return c.JSON(h.Snippets.Tags())
}
