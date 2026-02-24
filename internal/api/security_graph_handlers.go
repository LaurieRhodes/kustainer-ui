package api

import "github.com/gofiber/fiber/v2"

// SecurityGraphPage renders the Security Graph explorer page.
func (h *Handler) SecurityGraphPage(c *fiber.Ctx) error {
	return c.Render("pages/security-graph", fiber.Map{
		"Title": "Security Graph",
	}, "layout/base")
}
