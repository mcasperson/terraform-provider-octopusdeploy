package octopusdeploy_framework

import (
	"context"
	"fmt"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client/ratelimit"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/configuration"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/spaces"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"go/version"
	"net/url"
	"sync"
)

type Config struct {
	Address        string
	ApiKey         string
	AccessToken    string
	SpaceID        string
	Client         *client.Client
	OctopusVersion string
	// Can be nil when server doesn't support feature toggles API endpoint
	FeatureToggles map[string]bool

	// Set once a resource of this run has written the audit stream configuration. Guarded by auditStreamLock.
	auditStreamWritten bool

	// The values the resources of this run give to the server-wide settings, by section and setting.
	configurationClaims sync.Map

	// The settings the resources of this run give to the built-in feeds, by the ID of the space in lower case.
	builtInFeedClaims sync.Map

	// The settings the resources of this run give to the built-in rate limiting policies, by slug.
	rateLimitingPolicyClaims sync.Map

	// The settings for Automatic Release Creation the resources of this run give to the projects, by project ID in lower case.
	releaseCreationClaims sync.Map

	// Whether the last write of this run to that setting switched it on (true) or off (false), by project ID in lower case.
	releaseCreationWrites sync.Map

	// The name of the channel that the resources of this run make the default of each project, by project ID in lower case.
	defaultChannelClaims sync.Map

	// The machines that the resources of this run manage a Kubernetes monitor for, in lower case.
	kubernetesMonitorClaims sync.Map

	// The settings the resources of this run give to the dashboards, by space ID in lower case.
	dashboardConfigurationClaims sync.Map

	// The settings the resources of this run give to the one upgrade configuration, by attribute name.
	upgradeConfigurationClaims sync.Map

	// The settings the resources of this run give to the one telemetry configuration, by attribute name.
	telemetryConfigurationClaims sync.Map

	// The settings the resources of this run give to the one signing key configuration, by attribute name.
	signingKeyConfigurationClaims sync.Map

	// The server_uri the resources of this run give to the one server configuration, keyed "server_uri".
	serverConfigurationClaims sync.Map

	// The settings the resources of this run give to the one OpenTelemetry trace file export configuration, by attribute name.
	openTelemetryTraceFileExportClaims sync.Map

	// The settings the resources of this run give to the one maintenance configuration, by attribute name.
	maintenanceConfigurationClaims sync.Map

	// The retention_days the resources of this run give to the one retention default configuration, keyed "retention_days".
	retentionDefaultConfigurationClaims sync.Map

	// The spaces whose dashboard configuration this run has written, by space ID in lower case.
	dashboardConfigurationWrites sync.Map

	// The environments the resources of this run give to the project scopes of the deployment freezes, by freezeScopeKey.
	freezeScopeClaims sync.Map

	// The scopes of deployment freezes that this run keeps (true) or removes (false), by freezeScopeKey and that value.
	freezeScopePlans sync.Map

	// The scopes of deployment freezes that this run has written, by freezeScopeKey.
	freezeScopeWrites sync.Map

	// The tenant scopes of deployment freezes that this run destroys, by freezeScopeKey.
	freezeTenantRemovals sync.Map
}

func (c *Config) SetOctopus(ctx context.Context) diag.Diagnostics {
	tflog.Debug(ctx, "SetOctopus")

	diags := diag.Diagnostics{}

	if clientError := c.GetClient(ctx); clientError != nil {
		diags.AddError("failed to load client", clientError.Error())
		return diags
	}

	if versionError := c.SetOctopusVersion(ctx); versionError != nil {
		diags.AddError("failed to load Octopus Server version", versionError.Error())
		return diags
	}

	c.SetFeatureToggles(ctx)

	tflog.Debug(ctx, "SetOctopus completed")
	return diags
}

func (c *Config) GetClient(ctx context.Context) error {
	tflog.Debug(ctx, "GetClient")

	octopus, err := getClientForDefaultSpace(c, ctx)
	if err != nil {
		return err
	}

	if len(c.SpaceID) > 0 {
		space, err := spaces.GetByID(octopus, c.SpaceID)
		if err != nil {
			return err
		}

		octopus, err = getClientForSpace(c, ctx, space.GetID())
		if err != nil {
			return err
		}
	}

	c.Client = octopus

	createdClient := octopus != nil
	tflog.Debug(ctx, fmt.Sprintf("GetClient completed: %t", createdClient))
	return nil
}

func (c *Config) SetFeatureToggles(ctx context.Context) {
	tflog.Debug(ctx, "SetFeatureToggles")

	response, err := configuration.Get(c.Client, &configuration.FeatureToggleConfigurationQuery{})
	if err != nil {
		tflog.Debug(ctx, fmt.Sprintf("Unable to load feature toggles: %q", err.Error()))
		c.FeatureToggles = nil
		return
	}

	features := make(map[string]bool, len(response.FeatureToggles))
	for _, feature := range response.FeatureToggles {
		features[feature.Name] = feature.IsEnabled
	}

	c.FeatureToggles = features

	tflog.Debug(ctx, fmt.Sprintf("SetFeatureToggles completed with %d features", len(c.FeatureToggles)))
}

func (c *Config) SetOctopusVersion(ctx context.Context) error {
	tflog.Debug(ctx, "SetOctopusVersion")

	root, err := client.GetServerRoot(c.Client)
	if err != nil {
		return err
	}

	c.OctopusVersion = root.Version
	tflog.Debug(ctx, fmt.Sprintf("SetOctopusVersion completed with %s", c.OctopusVersion))

	return nil
}

func getClientForDefaultSpace(c *Config, ctx context.Context) (*client.Client, error) {
	return getClientForSpace(c, ctx, "")
}

func getClientForSpace(c *Config, ctx context.Context, spaceID string) (*client.Client, error) {
	apiURL, err := url.Parse(c.Address)
	if err != nil {
		return nil, err
	}

	credential, err := getApiCredential(c, ctx)
	if err != nil {
		return nil, err
	}

	httpClient := errors.NewErrorBodyHTTPClient(ratelimit.NewHttpClient(nil, ratelimit.DefaultOptions()))
	return client.NewClientWithCredentials(httpClient, apiURL, credential, spaceID, "TerraformProvider")
}

func getApiCredential(c *Config, ctx context.Context) (client.ICredential, error) {
	tflog.Debug(ctx, "GetClient: Trying the following auth methods in order of priority - APIKey, AccessToken")

	if c.ApiKey != "" {
		tflog.Debug(ctx, "GetClient: Attempting to authenticate with API Key")
		credential, err := client.NewApiKey(c.ApiKey)
		if err != nil {
			return nil, err
		}

		return credential, nil
	} else {
		tflog.Debug(ctx, "GetClient: No API Key found")
	}

	if c.AccessToken != "" {
		tflog.Debug(ctx, "GetClient: Attempting to authenticate with Access Token")
		credential, err := client.NewAccessToken(c.AccessToken)
		if err != nil {
			return nil, err
		}

		return credential, nil
	} else {
		tflog.Debug(ctx, "GetClient: No Access Token found")
	}

	return nil, fmt.Errorf("either an APIKey or an AccessToken is required to connect to the Octopus Server instance")
}

func DataSourceConfiguration(req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) *Config {
	if req.ProviderData == nil {
		return nil
	}

	config, ok := req.ProviderData.(*Config)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *Config, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return nil
	}

	return config
}

func ResourceConfiguration(req resource.ConfigureRequest, resp *resource.ConfigureResponse) *Config {
	if req.ProviderData == nil {
		return nil
	}

	config, ok := req.ProviderData.(*Config)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *Config, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return nil
	}

	return config
}

// FeatureToggleEnabled Reports whether feature toggle enabled on connected Octopus Server instance.
func (c *Config) FeatureToggleEnabled(toggle string) bool {
	if c.FeatureToggles == nil {
		return true
	}

	if enabled, ok := c.FeatureToggles[toggle]; ok {
		return enabled
	}

	return false
}

// FeatureToggleEnabledOrRetired reports whether a feature is available when Octopus
// deletes its toggle once the feature is generally available. A server that still
// lists the toggle answers with the toggle's value. A server that does not list it
// has the feature when it is at least retiredInVersion, the first release without
// the toggle; an older server that does not list it predates the feature.
func (c *Config) FeatureToggleEnabledOrRetired(toggle string, retiredInVersion string) bool {
	if c.FeatureToggles == nil {
		return false
	}

	if enabled, ok := c.FeatureToggles[toggle]; ok {
		return enabled
	}

	return c.IsVersionSameOrGreaterThan(retiredInVersion)
}

// EnsureResourceCompatibilityByFeature Reports whether resource is compatible with current instance of Octopus Server by .
// Returns diagnostics with error when resource is incompatible and empty diagnostics for compatible resources
func (c *Config) EnsureResourceCompatibilityByFeature(resourceName string, toggle string) diag.Diagnostics {
	diags := diag.Diagnostics{}

	if c.FeatureToggleEnabled(toggle) {
		return diags
	}

	summary := fmt.Sprintf("The '%s' resource is not supported by the connected Octopus Deploy instance", resourceName)
	detail := fmt.Sprintf("This resource requires feature toggle '%s' to be enabled.", toggle)
	diags.AddError(summary, detail)

	return diags
}

// EnsureResourceCompatibilityByVersion Reports whether resource is compatible with current version of Octopus Server.
// Returns diagnostics with error when resource is incompatible and empty diagnostics for compatible resources
//
// Example: '2025.1' - first version where resource can be used
func (c *Config) EnsureResourceCompatibilityByVersion(resourceName string, version string) diag.Diagnostics {
	diags := diag.Diagnostics{}

	if c.IsVersionSameOrGreaterThan(version) {
		return diags
	}

	summary := fmt.Sprintf("The '%s' resource is not supported by the current Octopus Deploy server version", resourceName)
	detail := fmt.Sprintf("This resource requires Octopus Deploy server version %s or later. The connected server is running version %s, which is incompatible with this resource.", version, c.OctopusVersion)
	diags.AddError(summary, detail)

	return diags
}

func (c *Config) IsVersionSameOrGreaterThan(minVersion string) bool {
	if c.OctopusVersion == "0.0.0-local" {
		return true // Always true for local instance
	}

	diff := version.Compare(fmt.Sprintf("go%s", c.OctopusVersion), fmt.Sprintf("go%s", minVersion))

	return diff == 1 || diff == 0
}
