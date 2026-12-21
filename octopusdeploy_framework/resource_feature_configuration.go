package octopusdeploy_framework

import (
	"context"
	"net/http"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type featureConfigurationResource struct {
	*Config
}

var _ resource.Resource = &featureConfigurationResource{}
var _ resource.ResourceWithConfigValidators = &featureConfigurationResource{}
var _ resource.ResourceWithImportState = &featureConfigurationResource{}

func NewFeatureConfigurationResource() resource.Resource {
	return &featureConfigurationResource{}
}

func (r *featureConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.FeatureConfigurationResourceName)
}

func (r *featureConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.FeatureConfigurationSchema{}.GetResourceSchema()
}

func (r *featureConfigurationResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return schemas.FeatureConfigurationSchema{}.GetResourceConfigValidators()
}

func (r *featureConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *featureConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *featureConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.FeatureConfigurationResourceDescription)

	var plan schemas.FeatureConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := modifyFeatureConfiguration(r.Client, featureConfigurationRequest(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create feature configuration", err.Error())
		return
	}

	state := plan
	flattenFeatureConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *featureConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.FeatureConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := getFeatureConfiguration(r.Client)
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load feature configuration", err.Error())
		return
	}

	flattenFeatureConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the features the plan names. Octopus leaves the features a
// request says nothing about alone, which is how an attribute this resource
// leaves out keeps the value the instance holds for it.
func (r *featureConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.FeatureConfigurationResourceDescription)

	var plan schemas.FeatureConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := modifyFeatureConfiguration(r.Client, featureConfigurationRequest(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to update feature configuration", err.Error())
		return
	}

	state := plan
	flattenFeatureConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete leaves the configuration alone, because Octopus offers no way of
// removing it or of handing a feature back to it: the values this resource wrote
// are the values the instance keeps until something else writes them.
func (r *featureConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.FeatureConfigurationResourceDescription)
}

// featureConfiguration is the FeaturesConfigurationResource the feature
// configuration endpoints read and write. The resource is a singleton addressed
// by a fixed ID rather than one Octopus allocates, and it is system wide, so
// unlike most Octopus documents it belongs to no space.
//
// Every property is read as a pointer because Octopus answers a feature it was
// not told about as the value the instance holds for it and a property it holds
// nothing for as null, and a resource has to tell those apart from a feature
// that is switched off.
type featureConfiguration struct {
	BuiltInWorkerEnabled                     *bool   `json:"IsBuiltInWorkerEnabled,omitempty"`
	CommunityActionTemplatesEnabled          *bool   `json:"IsCommunityActionTemplatesEnabled,omitempty"`
	CompositeDockerHubRegistryFeedEnabled    *bool   `json:"IsCompositeDockerHubRegistryFeedEnabled,omitempty"`
	ConfigureFeedsWithLocalOrSmbPathsEnabled *bool   `json:"IsConfigureFeedsWithLocalOrSmbPathsEnabled,omitempty"`
	DefaultPowerShellEdition                 *string `json:"DefaultPowerShellEdition,omitempty"`
	ExperimentalUIFeatureEnabled             *bool   `json:"IsExperimentalUIFeatureEnabled,omitempty"`
	GitHubAppEnabled                         *bool   `json:"IsGitHubAppEnabled,omitempty"`
	HelpSidebarEnabled                       *bool   `json:"IsHelpSidebarEnabled,omitempty"`
	HelpSidebarSupportLink                   *string `json:"HelpSidebarSupportLink"`
	HelpSidebarSupportLinkLabel              *string `json:"HelpSidebarSupportLinkLabel"`
	KubernetesCloudTargetDiscoveryEnabled    *bool   `json:"IsKubernetesCloudTargetDiscoveryEnabled,omitempty"`
	ProjectsPageOnboardingEnabled            *bool   `json:"IsProjectsPageOnboardingEnabled,omitempty"`
	WebhookTriggerEnabled                    *bool   `json:"IsWebhookTriggerEnabled,omitempty"`
}

func featureConfigurationPath() string {
	return "/api/featuresconfiguration"
}

// getFeatureConfiguration reads the feature configuration of the instance, which
// Octopus answers whether or not anything has ever been written to it.
func getFeatureConfiguration(client newclient.Client) (*featureConfiguration, error) {
	return newclient.Get[featureConfiguration](client.HttpSession(), featureConfigurationPath())
}

// modifyFeatureConfiguration writes the features a request names. Octopus leaves
// the features it says nothing about alone, but replaces the help sidebar link,
// its label and the default PowerShell edition with whatever the request names,
// clearing the ones it leaves out.
func modifyFeatureConfiguration(client newclient.Client, configuration *featureConfiguration) (*featureConfiguration, error) {
	return newclient.Put[featureConfiguration](client.HttpSession(), featureConfigurationPath(), configuration)
}

// featureConfigurationRequest composes the request a resource asks for. The
// features it leaves out are sent as nothing at all, which is how Octopus is
// told to leave them alone, and the properties it clears by leaving them out are
// sent the same way, because that is what clearing them is.
func featureConfigurationRequest(model *schemas.FeatureConfigurationResourceModel) *featureConfiguration {
	return &featureConfiguration{
		BuiltInWorkerEnabled:                     featureConfigurationBoolValue(model.BuiltInWorkerEnabled),
		CommunityActionTemplatesEnabled:          featureConfigurationBoolValue(model.CommunityActionTemplatesEnabled),
		CompositeDockerHubRegistryFeedEnabled:    featureConfigurationBoolValue(model.CompositeDockerHubRegistryFeedEnabled),
		ConfigureFeedsWithLocalOrSmbPathsEnabled: featureConfigurationBoolValue(model.ConfigureFeedsWithLocalOrSmbPathsEnabled),
		DefaultPowerShellEdition:                 featureConfigurationStringValue(model.DefaultPowerShellEdition),
		GitHubAppEnabled:                         featureConfigurationBoolValue(model.GitHubAppEnabled),
		HelpSidebarEnabled:                       featureConfigurationBoolValue(model.HelpSidebarEnabled),
		HelpSidebarSupportLink:                   featureConfigurationStringValue(model.HelpSidebarSupportLink),
		HelpSidebarSupportLinkLabel:              featureConfigurationStringValue(model.HelpSidebarSupportLinkLabel),
		KubernetesCloudTargetDiscoveryEnabled:    featureConfigurationBoolValue(model.KubernetesCloudTargetDiscoveryEnabled),
		ProjectsPageOnboardingEnabled:            featureConfigurationBoolValue(model.ProjectsPageOnboardingEnabled),
		WebhookTriggerEnabled:                    featureConfigurationBoolValue(model.WebhookTriggerEnabled),
	}
}

// flattenFeatureConfiguration copies what Octopus reports into a resource model.
// The one feature Octopus reports but never writes is copied as it reports it,
// which is the only way this resource can know it.
func flattenFeatureConfiguration(configuration *featureConfiguration, model *schemas.FeatureConfigurationResourceModel) {
	model.ID = types.StringValue(schemas.FeatureConfigurationID)
	model.BuiltInWorkerEnabled = featureConfigurationBoolValueFromAPI(configuration.BuiltInWorkerEnabled)
	model.CommunityActionTemplatesEnabled = featureConfigurationBoolValueFromAPI(configuration.CommunityActionTemplatesEnabled)
	model.CompositeDockerHubRegistryFeedEnabled = featureConfigurationBoolValueFromAPI(configuration.CompositeDockerHubRegistryFeedEnabled)
	model.ConfigureFeedsWithLocalOrSmbPathsEnabled = featureConfigurationBoolValueFromAPI(configuration.ConfigureFeedsWithLocalOrSmbPathsEnabled)
	model.DefaultPowerShellEdition = featureConfigurationStringValueFromAPI(configuration.DefaultPowerShellEdition)
	model.ExperimentalUIFeatureEnabled = featureConfigurationBoolValueFromAPI(configuration.ExperimentalUIFeatureEnabled)
	model.GitHubAppEnabled = featureConfigurationBoolValueFromAPI(configuration.GitHubAppEnabled)
	model.HelpSidebarEnabled = featureConfigurationBoolValueFromAPI(configuration.HelpSidebarEnabled)
	model.HelpSidebarSupportLink = featureConfigurationStringValueFromAPI(configuration.HelpSidebarSupportLink)
	model.HelpSidebarSupportLinkLabel = featureConfigurationStringValueFromAPI(configuration.HelpSidebarSupportLinkLabel)
	model.KubernetesCloudTargetDiscoveryEnabled = featureConfigurationBoolValueFromAPI(configuration.KubernetesCloudTargetDiscoveryEnabled)
	model.ProjectsPageOnboardingEnabled = featureConfigurationBoolValueFromAPI(configuration.ProjectsPageOnboardingEnabled)
	model.WebhookTriggerEnabled = featureConfigurationBoolValueFromAPI(configuration.WebhookTriggerEnabled)
}

// featureConfigurationBoolValue reads a configured feature, answering nil for the
// null and unknown values of a feature this resource leaves to the instance.
func featureConfigurationBoolValue(value types.Bool) *bool {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	result := value.ValueBool()
	return &result
}

// featureConfigurationBoolValueFromAPI reads a feature Octopus reported,
// answering null for the nil it reports for a feature it holds nothing for.
func featureConfigurationBoolValueFromAPI(value *bool) types.Bool {
	if value == nil {
		return types.BoolNull()
	}

	return types.BoolValue(*value)
}

// featureConfigurationStringValue reads a configured string, answering nil both
// for the null and unknown values that have no counterpart in the API and for
// the absence of one, which is how Octopus is told to clear the property.
func featureConfigurationStringValue(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	result := value.ValueString()
	return &result
}

// featureConfigurationStringValueFromAPI reads a string Octopus reported,
// answering null for the nil it reports for a property that holds nothing.
func featureConfigurationStringValueFromAPI(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}

	return types.StringValue(*value)
}
