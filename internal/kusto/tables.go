package kusto

import (
	"fmt"
	"kustainer-ui/internal/models"
)

// ListTables returns all tables in a database.
func (c *Client) ListTables(database string) ([]models.Table, error) {
	// Use .show tables command (need to be in database context)
	result, err := c.ExecuteQuery(database, ".show tables")
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}

	if len(result.Tables) == 0 {
		return []models.Table{}, nil
	}

	// Parse the response - first table contains table names
	tables := make([]models.Table, 0)

	if len(result.Tables) > 0 {
		table := result.Tables[0]
		for _, row := range table.Rows {
			if len(row) >= 1 {
				tableName := fmt.Sprintf("%v", row[0])
				if tableName != "" {
					tables = append(tables, models.Table{
						Name:     tableName,
						Database: database,
					})
				}
			}
		}
	}

	return tables, nil
}

// GetTableSchema returns the schema (columns) for a specific table.
func (c *Client) GetTableSchema(database, tableName string) ([]models.Column, error) {
	// Use getschema operator (no parentheses needed)
	cmd := fmt.Sprintf("%s | getschema", tableName)
	result, err := c.ExecuteQuery(database, cmd)
	if err != nil {
		return nil, fmt.Errorf("get table schema: %w", err)
	}

	if len(result.Tables) == 0 {
		return []models.Column{}, nil
	}

	columns := make([]models.Column, 0)
	table := result.Tables[0]

	// getschema returns: ColumnName, ColumnOrdinal, DataType, ColumnType
	for _, row := range table.Rows {
		if len(row) >= 3 {
			columnName := fmt.Sprintf("%v", row[0])
			dataType := fmt.Sprintf("%v", row[2])

			// Map .NET types to KQL types for display
			displayType := dataType
			switch dataType {
			case "System.Object":
				displayType = "dynamic"
			case "System.String":
				displayType = "string"
			case "System.Int32":
				displayType = "int"
			case "System.Int64":
				displayType = "long"
			case "System.Double":
				displayType = "real"
			case "System.DateTime":
				displayType = "datetime"
			case "System.Boolean", "System.SByte":
				displayType = "bool"
			case "System.TimeSpan":
				displayType = "timespan"
			case "System.Guid":
				displayType = "guid"
			case "System.Decimal":
				displayType = "decimal"
			}

			columns = append(columns, models.Column{
				Name:     columnName,
				DataType: displayType,
			})
		}
	}

	return columns, nil
}

// CreateTable creates a new table with the given schema.
func (c *Client) CreateTable(database, command string) error {
	// Use ExecuteManagement for .create commands
	_, err := c.ExecuteManagement("", command)
	if err != nil {
		return fmt.Errorf("create table: %w", err)
	}
	return nil
}

// DropTable deletes a table.
func (c *Client) DropTable(database, tableName string) error {
	cmd := fmt.Sprintf(".drop table %s", tableName)
	_, err := c.ExecuteManagement("", cmd)
	if err != nil {
		return fmt.Errorf("drop table: %w", err)
	}
	return nil
}
