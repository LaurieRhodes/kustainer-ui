package detections

import (
	"fmt"
	"time"

	"kustainer-ui/internal/kusto"
)

// FromSentinelRule converts a Sentinel analytics rule to a local DetectionRule.
func FromSentinelRule(rule kusto.SentinelAnalyticsRule, connectionID, connectionName string) DetectionRule {
	now := time.Now()
	p := rule.Properties

	// Convert entity mappings
	var mappings []EntityMapping
	for _, em := range p.EntityMappings {
		mapping := EntityMapping{
			EntityType: em.EntityType,
		}
		for _, fm := range em.FieldMappings {
			mapping.FieldMappings = append(mapping.FieldMappings, FieldMapping{
				Identifier: fm.Identifier,
				ColumnName: fm.ColumnName,
			})
		}
		mappings = append(mappings, mapping)
	}

	// Determine folder from first tactic or "Imported"
	folder := "Imported"
	if len(p.Tactics) > 0 {
		folder = p.Tactics[0]
	}

	det := DetectionRule{
		ID:          fmt.Sprintf("det_%d", time.Now().UnixNano()),
		Name:        p.DisplayName,
		Description: p.Description,
		Query:       p.Query,
		Severity:    p.Severity,
		Folder:      folder,
		CreatedAt:   now,
		UpdatedAt:   now,

		MitreTactics:    p.Tactics,
		MitreTechniques: p.Techniques,

		// Deployment spec
		QueryFrequency:      p.QueryFrequency,
		QueryPeriod:         p.QueryPeriod,
		TriggerOperator:     p.TriggerOperator,
		TriggerThreshold:    p.TriggerThreshold,
		EventGrouping:       "",
		EntityMappings:      mappings,
		CustomDetails:       p.CustomDetails,
		SuppressionEnabled:  p.SuppressionEnabled,
		SuppressionDuration: p.SuppressionDuration,

		// Lineage
		Source:         "sentinel-import",
		SentinelRuleID: rule.Name, // ARM resource name is the GUID
		TemplateID:     p.AlertRuleTemplateName,
		ConnectionID:   connectionID,
		ConnectionName: connectionName,
		ImportedAt:     &now,
		RemoteEnabled:  p.Enabled,
		RemoteModified: p.LastModifiedUtc,
	}

	if p.EventGroupingSettings != nil {
		det.EventGrouping = p.EventGroupingSettings.AggregationKind
	}

	return det
}
