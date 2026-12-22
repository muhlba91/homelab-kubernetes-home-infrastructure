package scaleway

// Config defines configuration data for Scaleway.
type Config struct {
	// OrganizationID is the Scaleway organization ID.
	OrganizationID string `yaml:"organizationId,omitempty"`
	// Project is the Scaleway project ID.
	Project string `yaml:"project,omitempty"`
}
