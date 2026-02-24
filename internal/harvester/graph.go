package harvester

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// GraphClient provides paginated access to Microsoft Graph REST APIs.
// It handles @odata.nextLink pagination, rate-limit backoff via Retry-After,
// and exponential retry for transient errors.
type GraphClient struct {
	tokenFunc func() (string, error) // Returns a valid Graph bearer token
	http      *http.Client
}

// NewGraphClient creates a Graph REST client using the provided token function.
func NewGraphClient(tokenFunc func() (string, error)) *GraphClient {
	return &GraphClient{
		tokenFunc: tokenFunc,
		http: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

const graphBaseURL = "https://graph.microsoft.com/v1.0"

// GraphListResponse is the standard Graph API paginated response envelope.
type GraphListResponse struct {
	Value    []map[string]interface{} `json:"value"`
	NextLink string                   `json:"@odata.nextLink,omitempty"`
}

// User $select fields — comprehensive set that works with User.Read.All / Directory.Read.All.
// Grouped by category, matching the Function App's property groups but in a single call.
var userSelectFields = strings.Join([]string{
	// Core identity
	"id", "accountEnabled", "displayName", "givenName", "surname",
	"userPrincipalName", "mail", "mailNickname",
	// Job & organisation
	"jobTitle", "department", "companyName", "officeLocation",
	// Contact
	"businessPhones", "mobilePhone", "faxNumber",
	"streetAddress", "city", "state", "postalCode", "country",
	"otherMails", "proxyAddresses", "imAddresses",
	// Classification
	"userType", "creationType", "externalUserState",
	"preferredLanguage", "usageLocation", "preferredDataLocation",
	// Dates
	"createdDateTime", "deletedDateTime",
	"lastPasswordChangeDateTime", "signInSessionsValidFromDateTime",
	// Employee
	"employeeId", "employeeType", "employeeHireDate", "employeeLeaveDateTime",
	// On-premises sync
	"onPremisesDistinguishedName", "onPremisesDomainName",
	"onPremisesLastSyncDateTime", "onPremisesSamAccountName",
	"onPremisesSecurityIdentifier", "onPremisesSyncEnabled",
	"onPremisesUserPrincipalName", "onPremisesImmutableId",
	"onPremisesExtensionAttributes",
	// Licensing & plans
	"assignedLicenses", "assignedPlans", "provisionedPlans",
	"licenseAssignmentStates",
	// Security
	"securityIdentifier", "identities",
	"passwordPolicies",
	// Flags
	"isResourceAccount", "showInAddressList",
	"ageGroup", "consentProvidedForMinor", "legalAgeGroupClassification",
}, ",")

// Group $select fields — comprehensive set for Directory.Read.All.
var groupSelectFields = strings.Join([]string{
	// Core
	"id", "displayName", "description", "mail", "mailEnabled", "mailNickname",
	"securityEnabled", "groupTypes", "visibility",
	// Classification & lifecycle
	"classification", "createdDateTime", "deletedDateTime",
	"expirationDateTime", "renewedDateTime",
	"isAssignableToRole",
	// Membership
	"membershipRule", "membershipRuleProcessingState",
	// On-premises sync
	"onPremisesDomainName", "onPremisesLastSyncDateTime",
	"onPremisesNetBiosName", "onPremisesSamAccountName",
	"onPremisesSecurityIdentifier", "onPremisesSyncEnabled",
	"onPremisesProvisioningErrors",
	// Settings
	"preferredLanguage", "preferredDataLocation",
	"proxyAddresses", "theme",
	"resourceBehaviorOptions", "resourceProvisioningOptions",
	// Licensing
	"assignedLicenses", "assignedLabels",
	// Security
	"securityIdentifier",
}, ",")

// Member $select fields for group membership enumeration.
var memberSelectFields = "id,displayName,userPrincipalName,userType"

// ServicePrincipal $select fields — captures identity, credential, and permission metadata.
var servicePrincipalSelectFields = strings.Join([]string{
	// Core identity
	"id", "appId", "displayName", "servicePrincipalType",
	"accountEnabled", "appDisplayName",
	// Classification
	"servicePrincipalNames", "tags", "notes",
	"appOwnerOrganizationId", "signInAudience",
	// Credentials (expiry tracking)
	"keyCredentials", "passwordCredentials",
	// Configuration
	"appRoles", "appRoleAssignmentRequired",
	"oauth2PermissionScopes", "resourceSpecificApplicationPermissions",
	"replyUrls", "homepage", "logoutUrl",
	"notificationEmailAddresses",
	// Dates
	"createdDateTime", "deletedDateTime",
	// On-premises
	"alternativeNames",
	// Info
	"info", "verifiedPublisher",
}, ",")

// Application $select fields — app registration definition with security-relevant properties.
var applicationSelectFields = strings.Join([]string{
	// Core
	"id", "appId", "displayName", "description",
	"signInAudience", "createdDateTime", "deletedDateTime",
	// Credentials (critical for secret/cert expiry monitoring)
	"keyCredentials", "passwordCredentials",
	// API permissions
	"requiredResourceAccess",
	// Configuration
	"web", "spa", "publicClient", "api",
	"appRoles", "oauth2RequirePostResponse",
	"identifierUris", "tags", "notes",
	// Publishing
	"info", "verifiedPublisher", "publisherDomain",
	"certification",
	// Ownership
	"groupMembershipClaims", "optionalClaims",
	"parentalControlSettings",
	"isFallbackPublicClient", "defaultRedirectUri",
	"tokenEncryptionKeyId",
}, ",")

// DirectoryRole $select fields.
var directoryRoleSelectFields = "id,displayName,description,roleTemplateId"

// DirectoryRoleMember $select fields.
var directoryRoleMemberSelectFields = "id,displayName,userPrincipalName"

// ListUsers returns all Entra ID users with comprehensive properties.
func (c *GraphClient) ListUsers() ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/users?$select=%s&$top=999", graphBaseURL, userSelectFields)
	return c.paginatedGet(url, "users")
}

// ListGroups returns all Entra ID groups with comprehensive properties.
func (c *GraphClient) ListGroups() ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/groups?$select=%s&$top=999", graphBaseURL, groupSelectFields)
	return c.paginatedGet(url, "groups")
}

// ListGroupMembers returns all members of a specific group.
func (c *GraphClient) ListGroupMembers(groupID string) ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/groups/%s/members?$select=%s&$top=999", graphBaseURL, groupID, memberSelectFields)
	return c.paginatedGet(url, fmt.Sprintf("group %s members", groupID[:8]))
}

// ListServicePrincipals returns all Entra ID service principals (enterprise apps, managed identities, etc).
func (c *GraphClient) ListServicePrincipals() ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/servicePrincipals?$select=%s&$top=999", graphBaseURL, servicePrincipalSelectFields)
	return c.paginatedGet(url, "servicePrincipals")
}

// ListApplications returns all Entra ID app registrations owned by the tenant.
func (c *GraphClient) ListApplications() ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/applications?$select=%s&$top=999", graphBaseURL, applicationSelectFields)
	return c.paginatedGet(url, "applications")
}

// ListAppRoleAssignments returns all app role assignments for a specific service principal.
// These represent the API permissions (application roles) granted to the SP.
func (c *GraphClient) ListAppRoleAssignments(spID string) ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/servicePrincipals/%s/appRoleAssignments?$top=999", graphBaseURL, spID)
	return c.paginatedGet(url, fmt.Sprintf("sp %s appRoleAssignments", spID[:8]))
}

// ListDirectoryRoles returns all activated directory roles in the tenant.
func (c *GraphClient) ListDirectoryRoles() ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/directoryRoles?$select=%s", graphBaseURL, directoryRoleSelectFields)
	return c.paginatedGet(url, "directoryRoles")
}

// ListDirectoryRoleMembers returns all members of a specific directory role.
func (c *GraphClient) ListDirectoryRoleMembers(roleID string) ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/directoryRoles/%s/members?$select=%s", graphBaseURL, roleID, directoryRoleMemberSelectFields)
	return c.paginatedGet(url, fmt.Sprintf("role %s members", roleID[:8]))
}

// ListOAuth2PermissionGrants returns all delegated permission grants in the tenant.
// These represent consent given to service principals on behalf of users or the entire tenant.
func (c *GraphClient) ListOAuth2PermissionGrants() ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/oauth2PermissionGrants?$top=999", graphBaseURL)
	return c.paginatedGet(url, "oauth2PermissionGrants")
}

// ListConditionalAccessPolicies returns all conditional access policies in the tenant.
// Requires Policy.Read.All (pre-consented for Azure CLI client).
func (c *GraphClient) ListConditionalAccessPolicies() ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/identity/conditionalAccess/policies", graphBaseURL)
	return c.paginatedGet(url, "conditionalAccessPolicies")
}

// ListApplicationOwners returns owners of a specific app registration.
func (c *GraphClient) ListApplicationOwners(appObjectID string) ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/applications/%s/owners?$select=id,displayName,userPrincipalName", graphBaseURL, appObjectID)
	return c.paginatedGet(url, fmt.Sprintf("app %s owners", appObjectID[:8]))
}

// ListServicePrincipalOwners returns owners of a specific service principal.
func (c *GraphClient) ListServicePrincipalOwners(spID string) ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/servicePrincipals/%s/owners?$select=id,displayName,userPrincipalName", graphBaseURL, spID)
	return c.paginatedGet(url, fmt.Sprintf("sp %s owners", spID[:8]))
}

// paginatedGet follows @odata.nextLink pagination and collects all results.
func (c *GraphClient) paginatedGet(url string, label string) ([]map[string]interface{}, error) {
	var allResults []map[string]interface{}
	pageCount := 0

	for url != "" {
		pageCount++
		body, err := c.doGet(url)
		if err != nil {
			return allResults, fmt.Errorf("page %d of %s: %w", pageCount, label, err)
		}

		var resp GraphListResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return allResults, fmt.Errorf("unmarshal page %d of %s: %w", pageCount, label, err)
		}

		allResults = append(allResults, resp.Value...)
		url = resp.NextLink

		if pageCount%5 == 0 {
			log.Printf("[Harvester] Graph %s: %d records across %d pages so far", label, len(allResults), pageCount)
		}
	}

	log.Printf("[Harvester] Graph %s: %d total records (%d pages)", label, len(allResults), pageCount)
	return allResults, nil
}

// doGet executes a single GET request with auth, retry, and rate-limit handling.
func (c *GraphClient) doGet(url string) ([]byte, error) {
	const maxRetries = 3

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<uint(attempt-1)) * time.Second
			log.Printf("[Harvester] Graph retry %d/%d after %v for %s", attempt, maxRetries, backoff, truncateURL(url))
			time.Sleep(backoff)
		}

		token, err := c.tokenFunc()
		if err != nil {
			return nil, fmt.Errorf("acquire Graph token: %w", err)
		}

		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return nil, fmt.Errorf("create request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("ConsistencyLevel", "eventual")

		resp, err := c.http.Do(req)
		if err != nil {
			if attempt < maxRetries {
				continue
			}
			return nil, fmt.Errorf("http get: %w", err)
		}

		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		switch {
		case resp.StatusCode == http.StatusOK:
			return body, nil

		case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == 503:
			retryAfter := graphParseRetryAfter(resp.Header.Get("Retry-After"))
			log.Printf("[Harvester] Graph rate limited (%d), waiting %v", resp.StatusCode, retryAfter)
			time.Sleep(retryAfter)
			continue

		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			return nil, fmt.Errorf("Graph auth error %d: %s", resp.StatusCode, truncateBody(body))

		case resp.StatusCode == http.StatusNotFound:
			return nil, fmt.Errorf("Graph not found (404): %s", truncateURL(url))

		case resp.StatusCode >= 500:
			if attempt < maxRetries {
				continue
			}
			return nil, fmt.Errorf("Graph server error %d: %s", resp.StatusCode, truncateBody(body))

		default:
			return nil, fmt.Errorf("Graph unexpected status %d: %s", resp.StatusCode, truncateBody(body))
		}
	}

	return nil, fmt.Errorf("exhausted retries for %s", truncateURL(url))
}

// graphParseRetryAfter extracts a duration from the Retry-After header.
func graphParseRetryAfter(header string) time.Duration {
	if header == "" {
		return 10 * time.Second
	}
	if secs, err := strconv.Atoi(header); err == nil {
		return time.Duration(secs) * time.Second
	}
	if t, err := time.Parse(time.RFC1123, header); err == nil {
		delay := time.Until(t)
		if delay > 0 {
			return delay
		}
	}
	return 10 * time.Second
}
