package api

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/gofiber/fiber/v2"

	"kustainer-ui/internal/harvester"
)

// ─── ASIM Authentication Event Mock Data Seeder ──────────────────────────────
//
// Standalone endpoint to populate ASimAuthenticationEventLogs with realistic
// mock events tied to real harvested entities. In production, ASIM data arrives
// via diagnostic settings or blob ingestion. This seeder is for dev/demo use.
//
// Events are pushed into ASimAuthenticationEventLogsRaw as JSON records.
// The update policy fires ASimAuthenticationEventLogsExpand() to expand
// them into the final table — the same path used by the blob ingester.

const asimAuthSchema = "ASimAuthenticationEventLogs"
const asimAuthRawTable = "ASimAuthenticationEventLogsRaw"

// SeedASIMAuthEvents generates mock authentication events.
// POST /api/asim/seed  { "database": "AzureInventory" }
func (h *Handler) SeedASIMAuthEvents(c *fiber.Ctx) error {
	var req struct {
		Database string `json:"database"`
	}
	if err := c.BodyParser(&req); err != nil || req.Database == "" {
		return c.Status(400).JSON(fiber.Map{"error": "database required"})
	}

	// 1. Ensure schema is deployed (idempotent — .create-merge preserves data)
	dataDir := h.Harvester.Store().DataDir()
	content, err := harvester.GetSchemaContent(dataDir, asimAuthSchema)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": fmt.Sprintf("schema not found: %v", err)})
	}
	ing := harvester.NewIngester(h.Kusto)
	result := harvester.DeploySchema(ing, req.Database, content)
	if result.Error != "" {
		return c.Status(500).JSON(fiber.Map{"error": fmt.Sprintf("schema deploy: %s", result.Error)})
	}

	// 2. Query existing entities
	users := asimQueryUsers(h, req.Database)
	apps := asimQueryApps(h, req.Database)

	if len(users) == 0 {
		return c.Status(400).JSON(fiber.Map{"error": "no users found — run a harvest first"})
	}
	if len(apps) == 0 {
		apps = asimDefaultApps()
	}

	// 3. Generate events
	events := asimBuildEvents(users, apps)

	// 4. Ingest via Raw table (update policy expands into Final table)
	ingested, err := asimIngestEvents(h, req.Database, events)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": fmt.Sprintf("ingest: %v", err)})
	}

	return c.JSON(fiber.Map{
		"status":   "ok",
		"events":   ingested,
		"users":    len(users),
		"apps":     len(apps),
		"database": req.Database,
	})
}

// ─── Entity types ────────────────────────────────────────────────────────────

type asimUser struct {
	ID, DisplayName, UPN string
}

type asimApp struct {
	ID, DisplayName, AppID string
}

func asimDefaultApps() []asimApp {
	return []asimApp{
		{"00000003-0000-0000-c000-000000000000", "Microsoft Graph", "00000003-0000-0000-c000-000000000000"},
		{"00000002-0000-0ff1-ce00-000000000000", "Office 365 Exchange Online", "00000002-0000-0ff1-ce00-000000000000"},
	}
}

// ─── Entity queries ──────────────────────────────────────────────────────────

func asimQueryUsers(h *Handler, db string) []asimUser {
	result, err := h.Kusto.ExecuteQuery(db, "Users | project Id, DisplayName, UserPrincipalName | take 50")
	if err != nil {
		return nil
	}
	var out []asimUser
	if len(result.Tables) > 0 {
		for _, row := range result.Tables[0].Rows {
			if len(row) >= 3 {
				out = append(out, asimUser{fmt.Sprint(row[0]), fmt.Sprint(row[1]), fmt.Sprint(row[2])})
			}
		}
	}
	return out
}

func asimQueryApps(h *Handler, db string) []asimApp {
	result, err := h.Kusto.ExecuteQuery(db, "ServicePrincipals | project Id, DisplayName, AppId | take 30")
	if err != nil {
		return nil
	}
	var out []asimApp
	if len(result.Tables) > 0 {
		for _, row := range result.Tables[0].Rows {
			if len(row) >= 3 {
				out = append(out, asimApp{fmt.Sprint(row[0]), fmt.Sprint(row[1]), fmt.Sprint(row[2])})
			}
		}
	}
	return out
}

// ─── Event generation ────────────────────────────────────────────────────────

// asimAuthEvent uses JSON tags matching the ASIM schema column names.
// Only populated fields are serialised — the Expand function handles nulls.
type asimAuthEvent struct {
	TimeGenerated      time.Time `json:"TimeGenerated"`
	EventType          string    `json:"EventType"`
	EventSubType       string    `json:"EventSubType"`
	EventResult        string    `json:"EventResult"`
	EventResultDetails string    `json:"EventResultDetails,omitempty"`
	EventSeverity      string    `json:"EventSeverity"`
	EventProduct       string    `json:"EventProduct"`
	EventVendor        string    `json:"EventVendor"`
	ActorUserID        string    `json:"ActorUserID"`
	ActorUsername      string    `json:"ActorUsername"`
	ActorUserType      string    `json:"ActorUserType"`
	TargetUserID       string    `json:"TargetUserID,omitempty"`
	TargetUsername     string    `json:"TargetUsername,omitempty"`
	TargetUserType     string    `json:"TargetUserType,omitempty"`
	TargetAppID        string    `json:"TargetAppID"`
	TargetAppName      string    `json:"TargetAppName"`
	TargetAppType      string    `json:"TargetAppType"`
	SrcIPAddr          string    `json:"SrcIPAddr"`
	SrcGeoCountry      string    `json:"SrcGeoCountry"`
	SrcGeoCity         string    `json:"SrcGeoCity"`
	SrcGeoLatitude     float64   `json:"SrcGeoLatitude"`
	SrcGeoLongitude    float64   `json:"SrcGeoLongitude"`
	LogonMethod        string    `json:"LogonMethod"`
	LogonProtocol      string    `json:"LogonProtocol"`
}

type asimGeo struct {
	Country, City string
	Lat, Lon      float64
}

var (
	asimCorpIPs  = []string{"203.0.113.10", "203.0.113.11", "203.0.113.12"}
	asimVpnIPs   = []string{"198.51.100.20", "198.51.100.21"}
	asimSuspIPs  = []string{"203.0.113.200", "203.0.113.201", "203.0.113.202", "203.0.113.203"}
	asimHomeIPs  = []string{"192.0.2.100", "192.0.2.101", "192.0.2.102", "192.0.2.103"}
	asimNormGeos = []asimGeo{
		{"AU", "Melbourne", -37.8136, 144.9631},
		{"AU", "Sydney", -33.8688, 151.2093},
		{"AU", "Brisbane", -27.4698, 153.0251},
	}
	asimSuspGeos = []asimGeo{
		{"RU", "Moscow", 55.7558, 37.6173},
		{"CN", "Beijing", 39.9042, 116.4074},
		{"NG", "Lagos", 6.5244, 3.3792},
		{"KP", "Pyongyang", 39.0392, 125.7625},
	}
	asimMethods   = []string{"Password", "Certificate", "Passwordless", "MFA", "Token"}
	asimProtocols = []string{"OAuth2", "SAML2", "OpenIdConnect", "WS-Federation"}
	asimFailWhys  = []string{
		"Incorrect password", "Account locked", "MFA denied",
		"Expired credentials", "Account disabled", "Invalid username",
	}
)

func asimBuildEvents(users []asimUser, apps []asimApp) []asimAuthEvent {
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	now := time.Now().UTC()
	var events []asimAuthEvent

	topApps := apps
	if len(topApps) > 10 {
		topApps = topApps[:10]
	}

	pick := func(s []string) string { return s[r.Intn(len(s))] }
	pickGeo := func(gs []asimGeo) asimGeo { return gs[r.Intn(len(gs))] }
	pickApp := func() asimApp { return topApps[r.Intn(len(topApps))] }
	pickUser := func() asimUser { return users[r.Intn(len(users))] }
	mkts := func(base time.Time, hour, minute int) time.Time {
		return time.Date(base.Year(), base.Month(), base.Day(), hour, minute, r.Intn(60), 0, time.UTC)
	}

	mkev := func(t time.Time, u asimUser, a asimApp, result, details, severity, sub, method, ip string, geo asimGeo) asimAuthEvent {
		return asimAuthEvent{
			TimeGenerated: t, EventType: "Logon", EventSubType: sub,
			EventResult: result, EventResultDetails: details, EventSeverity: severity,
			EventProduct: "Entra ID", EventVendor: "Microsoft",
			ActorUserID: u.ID, ActorUsername: u.UPN, ActorUserType: "Regular",
			TargetUserID: u.ID, TargetUsername: u.UPN, TargetUserType: "Regular",
			TargetAppID: a.AppID, TargetAppName: a.DisplayName, TargetAppType: "SaaS application",
			SrcIPAddr: ip, SrcGeoCountry: geo.Country, SrcGeoCity: geo.City,
			SrcGeoLatitude: geo.Lat, SrcGeoLongitude: geo.Lon,
			LogonMethod: method, LogonProtocol: pick(asimProtocols),
		}
	}

	// ── Scenario 1: Normal logins (bulk) ──
	for day := 0; day < 30; day++ {
		base := now.AddDate(0, 0, -day)
		for _, user := range users {
			for j := 0; j < r.Intn(6); j++ {
				ip := pick(asimCorpIPs)
				if r.Float64() < 0.3 {
					ip = pick(asimHomeIPs)
				}
				events = append(events, mkev(
					mkts(base, 8+r.Intn(10), r.Intn(60)),
					user, pickApp(), "Success", "", "Informational", "Interactive",
					pick(asimMethods), ip, pickGeo(asimNormGeos),
				))
			}
		}
	}

	// ── Scenario 2: Scattered failures ──
	for day := 0; day < 30; day++ {
		base := now.AddDate(0, 0, -day)
		for i := 0; i < 1+r.Intn(3); i++ {
			user := pickUser()
			for j := 0; j < 1+r.Intn(2); j++ {
				events = append(events, mkev(
					mkts(base, r.Intn(24), r.Intn(60)),
					user, pickApp(), "Failure", pick(asimFailWhys), "Low", "Interactive",
					"Password", pick(asimCorpIPs), pickGeo(asimNormGeos),
				))
			}
		}
	}

	// ── Scenario 3: Brute force (1-2 users, last 7 days) ──
	bruteTargets := 1
	if len(users) > 5 {
		bruteTargets = 2
	}
	for i := 0; i < bruteTargets; i++ {
		user := pickUser()
		base := now.AddDate(0, 0, -r.Intn(7))
		startHour := r.Intn(24)
		app := pickApp()
		ip := pick(asimSuspIPs)
		geo := pickGeo(asimSuspGeos)

		for j := 0; j < 15+r.Intn(16); j++ {
			events = append(events, mkev(
				mkts(base, startHour, r.Intn(20)),
				user, app, "Failure", "Incorrect password", "Medium", "Interactive",
				"Password", ip, geo,
			))
		}
		if r.Float64() < 0.5 {
			events = append(events, mkev(
				mkts(base, startHour, 20+r.Intn(5)),
				user, app, "Success", "", "High", "Interactive",
				"Password", ip, geo,
			))
		}
	}

	// ── Scenario 4: Off-hours access (2-4am) ──
	for day := 0; day < 14; day++ {
		if r.Float64() > 0.3 {
			continue
		}
		events = append(events, mkev(
			mkts(now.AddDate(0, 0, -day), 2+r.Intn(2), r.Intn(60)),
			pickUser(), pickApp(), "Success", "", "Low", "Interactive",
			"MFA", pick(asimVpnIPs), asimNormGeos[0],
		))
	}

	// ── Scenario 5: Geo-anomalous logins ──
	for day := 0; day < 10; day++ {
		if r.Float64() > 0.2 {
			continue
		}
		events = append(events, mkev(
			mkts(now.AddDate(0, 0, -day), r.Intn(24), r.Intn(60)),
			pickUser(), pickApp(), "Success", "", "Medium", "Interactive",
			"Password", pick(asimSuspIPs), pickGeo(asimSuspGeos),
		))
	}

	// ── Scenario 6: Service principal auth ──
	for day := 0; day < 30; day++ {
		base := now.AddDate(0, 0, -day)
		for j := 0; j < 2+r.Intn(4); j++ {
			app := apps[r.Intn(len(apps))]
			method := "Certificate"
			if r.Float64() < 0.3 {
				method = "ClientSecret"
			}
			result, severity, details := "Success", "Informational", ""
			if r.Float64() < 0.05 {
				result, severity, details = "Failure", "Low", "Expired credentials"
			}
			e := asimAuthEvent{
				TimeGenerated: mkts(base, r.Intn(24), r.Intn(60)),
				EventType:     "Logon", EventSubType: "Service",
				EventResult: result, EventResultDetails: details, EventSeverity: severity,
				EventProduct: "Entra ID", EventVendor: "Microsoft",
				ActorUserID: app.ID, ActorUsername: app.DisplayName, ActorUserType: "Service",
				TargetAppID: app.AppID, TargetAppName: app.DisplayName, TargetAppType: "Service",
				SrcIPAddr: pick(asimCorpIPs), SrcGeoCountry: "AU", SrcGeoCity: "Melbourne",
				SrcGeoLatitude: -37.8136, SrcGeoLongitude: 144.9631,
				LogonMethod: method, LogonProtocol: "OAuth2",
			}
			events = append(events, e)
		}
	}

	return events
}

// ─── Ingestion via Raw table ─────────────────────────────────────────────────

// asimIngestEvents pushes events into ASimAuthenticationEventLogsRaw as JSON.
// The update policy fires ASimAuthenticationEventLogsExpand() which mv-expands
// the records array and projects into the final table columns.
func asimIngestEvents(h *Handler, db string, events []asimAuthEvent) (int, error) {
	ingested := 0
	batchSize := 200

	for i := 0; i < len(events); i += batchSize {
		end := i + batchSize
		if end > len(events) {
			end = len(events)
		}

		recordsJSON, err := json.Marshal(events[i:end])
		if err != nil {
			log.Printf("[ASIM] Warning: marshal batch at %d failed: %v", i, err)
			continue
		}

		cmd := fmt.Sprintf(".set-or-append %s <| print records = dynamic(%s)",
			asimAuthRawTable, string(recordsJSON))

		var ingestErr error
		for attempt := 0; attempt < 3; attempt++ {
			if _, ingestErr = h.Kusto.ExecuteManagement(db, cmd); ingestErr == nil {
				break
			}
			time.Sleep(time.Duration(100*(attempt+1)) * time.Millisecond)
		}
		if ingestErr != nil {
			log.Printf("[ASIM] Warning: batch at %d failed after retries: %v", i, ingestErr)
			continue
		}
		ingested += end - i

		if i+batchSize < len(events) {
			time.Sleep(50 * time.Millisecond)
		}
	}
	return ingested, nil
}
