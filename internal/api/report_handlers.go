package api

import (
	"encoding/json"

	"github.com/gofiber/fiber/v2"
	"kustainer-ui/internal/reports"
)

// ReportsPage renders the Reports explorer page.
func (h *Handler) ReportsPage(c *fiber.Ctx) error {
	return c.Render("pages/reports", fiber.Map{
		"Title": "Reports",
	}, "layout/base")
}

// ListReports returns all saved reports as JSON.
func (h *Handler) ListReports(c *fiber.Ctx) error {
	folder := c.Query("folder")
	rpts := h.Reports.List(folder)
	return c.JSON(rpts)
}

// CreateReport creates a new saved report.
func (h *Handler) CreateReport(c *fiber.Ctx) error {
	var r reports.SavedReport
	if err := json.Unmarshal(c.Body(), &r); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	if r.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name is required"})
	}
	created := h.Reports.Create(r)
	return c.Status(201).JSON(created)
}

// GetReport returns a single report by ID.
func (h *Handler) GetReport(c *fiber.Ctx) error {
	id := c.Params("id")
	r, ok := h.Reports.Get(id)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "report not found"})
	}
	return c.JSON(r)
}

// UpdateReport updates an existing saved report.
func (h *Handler) UpdateReport(c *fiber.Ctx) error {
	id := c.Params("id")
	var r reports.SavedReport
	if err := json.Unmarshal(c.Body(), &r); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	updated, ok := h.Reports.Update(id, r)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "report not found"})
	}
	return c.JSON(updated)
}

// DeleteReport removes a saved report.
func (h *Handler) DeleteReport(c *fiber.Ctx) error {
	id := c.Params("id")
	if !h.Reports.Delete(id) {
		return c.Status(404).JSON(fiber.Map{"error": "report not found"})
	}
	return c.JSON(fiber.Map{"deleted": true})
}

// UpdateReportRunStats updates last run time and result count.
func (h *Handler) UpdateReportRunStats(c *fiber.Ctx) error {
	id := c.Params("id")
	var body struct {
		Count int `json:"count"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	if !h.Reports.UpdateRunStats(id, body.Count) {
		return c.Status(404).JSON(fiber.Map{"error": "report not found"})
	}
	return c.JSON(fiber.Map{"updated": true})
}

// ListReportFolders returns distinct folder names.
func (h *Handler) ListReportFolders(c *fiber.Ctx) error {
	return c.JSON(h.Reports.Folders())
}
