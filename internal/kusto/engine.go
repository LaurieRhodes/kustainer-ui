package kusto

import (
	"kustainer-ui/internal/models"
)

// QueryEngine is the interface that both Kustainer (local) and ADX (remote) clients satisfy.
type QueryEngine interface {
	ExecuteQuery(database, query string) (*models.QueryResponse, error)
	ExecuteManagement(database, command string) (*models.QueryResponse, error)
}

// Verify all clients implement the interface at compile time.
var _ QueryEngine = (*Client)(nil)
var _ QueryEngine = (*ADXClient)(nil)
var _ QueryEngine = (*SentinelClient)(nil)
var _ QueryEngine = (*DataLakeClient)(nil)
var _ QueryEngine = (*ResourceGraphClient)(nil)
