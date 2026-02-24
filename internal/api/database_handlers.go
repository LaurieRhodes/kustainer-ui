package api

import (
	"fmt"
	"log"

	"github.com/gofiber/fiber/v2"
)

// ListDatabases returns databases as JSON/HTMX response.
func (h *Handler) ListDatabases(c *fiber.Ctx) error {
	databases, err := h.Kusto.ListDatabases()
	if err != nil {
		log.Printf("Error listing databases: %v", err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to list databases",
		})
	}

	if c.Get("HX-Request") != "" {
		return c.Render("components/database-list", fiber.Map{
			"Databases": databases,
		})
	}

	return c.JSON(databases)
}

// CreateDatabase creates a new database.
func (h *Handler) CreateDatabase(c *fiber.Ctx) error {
	var req struct {
		Name       string `json:"name" form:"name"`
		Persistent bool   `json:"persistent" form:"persistent"`
	}

	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request",
		})
	}

	if err := h.Kusto.CreateDatabase(req.Name, req.Persistent); err != nil {
		log.Printf("Error creating database: %v", err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create database",
		})
	}

	return c.Status(201).JSON(fiber.Map{
		"message": "Database created successfully",
	})
}

// DeleteDatabase deletes a database.
func (h *Handler) DeleteDatabase(c *fiber.Ctx) error {
	name := c.Params("name")

	if err := h.Kusto.DeleteDatabase(name); err != nil {
		log.Printf("Error deleting database: %v", err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete database",
		})
	}

	return c.JSON(fiber.Map{
		"message": "Database deleted successfully",
	})
}

// ListTables returns tables for a database.
func (h *Handler) ListTables(c *fiber.Ctx) error {
	dbName := c.Params("name")

	log.Printf("Fetching tables for database: %s", dbName)

	tables, err := h.Kusto.ListTables(dbName)
	if err != nil {
		log.Printf("Error listing tables for %s: %v", dbName, err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to list tables",
		})
	}

	log.Printf("Found %d tables in database %s", len(tables), dbName)
	return c.JSON(tables)
}

// GetTableSchema returns the schema for a specific table.
func (h *Handler) GetTableSchema(c *fiber.Ctx) error {
	dbName := c.Params("dbname")
	tableName := c.Params("tablename")

	log.Printf("Getting schema for %s.%s", dbName, tableName)

	columns, err := h.Kusto.GetTableSchema(dbName, tableName)
	if err != nil {
		log.Printf("Error getting schema for %s.%s: %v", dbName, tableName, err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to get table schema: " + err.Error(),
		})
	}

	log.Printf("Successfully retrieved %d columns for %s.%s", len(columns), dbName, tableName)
	return c.JSON(columns)
}

// ListFunctions returns functions for a database.
func (h *Handler) ListFunctions(c *fiber.Ctx) error {
	dbName := c.Params("name")

	log.Printf("Fetching functions for database: %s", dbName)

	result, err := h.Kusto.ExecuteQuery(dbName, ".show functions")
	if err != nil {
		log.Printf("Error listing functions for %s: %v", dbName, err)
		return c.JSON([]map[string]string{})
	}

	functions := []map[string]string{}
	if len(result.Tables) > 0 && len(result.Tables[0].Rows) > 0 {
		for _, row := range result.Tables[0].Rows {
			if len(row) > 0 {
				funcName := fmt.Sprintf("%v", row[0])
				functions = append(functions, map[string]string{
					"Name": funcName,
				})
			}
		}
	}

	log.Printf("Found %d functions in database %s", len(functions), dbName)
	return c.JSON(functions)
}
