package api

import "github.com/gofiber/fiber/v2"

// SettingsPage renders the Settings page.
func (h *Handler) SettingsPage(c *fiber.Ctx) error {
	return c.Render("pages/settings", fiber.Map{
		"Title": "Settings",
	}, "layout/base")
}
