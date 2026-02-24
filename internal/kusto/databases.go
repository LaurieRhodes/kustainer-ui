package kusto

import (
	"fmt"
	"kustainer-ui/internal/models"
)

// ListDatabases returns all databases from Kustainer.
func (c *Client) ListDatabases() ([]models.Database, error) {
	result, err := c.ExecuteManagement("", ".show databases")
	if err != nil {
		return nil, fmt.Errorf("list databases: %w", err)
	}

	if len(result.Tables) == 0 {
		return []models.Database{}, nil
	}

	// Parse the response table
	table := result.Tables[0]
	databases := make([]models.Database, 0, len(table.Rows))

	for _, row := range table.Rows {
		if len(row) < 1 {
			continue
		}

		db := models.Database{
			Name: fmt.Sprintf("%v", row[0]),
		}
		databases = append(databases, db)
	}

	return databases, nil
}

// CreateDatabase creates a new database.
func (c *Client) CreateDatabase(name string, persistent bool) error {
	var cmd string
	if persistent {
		cmd = fmt.Sprintf(
			`.create database %s persist (@"/kusto/tmp/Kusto.Personal/%s/md", @"/kusto/tmp/Kusto.Personal/%s/data")`,
			name, name, name,
		)
	} else {
		cmd = fmt.Sprintf(".create database %s volatile", name)
	}

	_, err := c.ExecuteManagement("", cmd)
	if err != nil {
		return fmt.Errorf("create database: %w", err)
	}

	return nil
}

// DeleteDatabase deletes a database.
func (c *Client) DeleteDatabase(name string) error {
	cmd := fmt.Sprintf(".drop database %s", name)
	_, err := c.ExecuteManagement("", cmd)
	if err != nil {
		return fmt.Errorf("delete database: %w", err)
	}

	return nil
}
