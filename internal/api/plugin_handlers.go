package api

import (
	"bytes"
	"io"

	"github.com/gofiber/fiber/v2"
)

// ListPlugins returns all installed plugins.
func (h *Handler) ListPlugins(c *fiber.Ctx) error {
	plugins := h.Harvester.Plugins().List()
	infos := make([]interface{}, 0, len(plugins))
	for _, p := range plugins {
		infos = append(infos, p.ToInfo())
	}
	return c.JSON(infos)
}

// GetPlugin returns a single plugin by ID.
func (h *Handler) GetPlugin(c *fiber.Ctx) error {
	id := c.Params("id")
	p, ok := h.Harvester.Plugins().Get(id)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "plugin not found"})
	}
	return c.JSON(p.ToInfo())
}

// InstallPlugin handles plugin zip upload and installation.
func (h *Handler) InstallPlugin(c *fiber.Ctx) error {
	file, err := c.FormFile("file")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "no file uploaded"})
	}

	// Read the uploaded file into memory for zip.NewReader
	src, err := file.Open()
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "could not open uploaded file"})
	}
	defer src.Close()

	data, err := io.ReadAll(src)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "could not read uploaded file"})
	}

	reader := bytes.NewReader(data)
	plugin, err := h.Harvester.Plugins().InstallFromZip(reader, int64(len(data)))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}

	return c.Status(201).JSON(plugin.ToInfo())
}

// UninstallPlugin removes a plugin by ID.
func (h *Handler) UninstallPlugin(c *fiber.Ctx) error {
	id := c.Params("id")
	if err := h.Harvester.Plugins().Uninstall(id); err != nil {
		return c.Status(404).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "uninstalled", "id": id})
}

// GetPluginUITypes returns merged UI type metadata from all installed plugins.
func (h *Handler) GetPluginUITypes(c *fiber.Ctx) error {
	types := h.Harvester.Plugins().AllUITypes()
	return c.JSON(types)
}
