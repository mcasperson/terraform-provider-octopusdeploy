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

type gitCommitSigningConfigurationResource struct {
	*Config
}

var _ resource.Resource = &gitCommitSigningConfigurationResource{}
var _ resource.ResourceWithImportState = &gitCommitSigningConfigurationResource{}

func NewGitCommitSigningConfigurationResource() resource.Resource {
	return &gitCommitSigningConfigurationResource{}
}

func (r *gitCommitSigningConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.GitCommitSigningConfigurationResourceName)
}

func (r *gitCommitSigningConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.GitCommitSigningConfigurationSchema{}.GetResourceSchema()
}

func (r *gitCommitSigningConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *gitCommitSigningConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *gitCommitSigningConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.GitCommitSigningConfigurationResourceDescription)

	var plan schemas.GitCommitSigningConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Octopus requires a value for the trailer flag with every request it
	// accepts, and a configuration naming none asks for no change to it, so
	// the flag the instance already holds is the one this write carries
	// rather than a default of the provider's own.
	if plan.AddCoAuthorTrailer.IsNull() || plan.AddCoAuthorTrailer.IsUnknown() {
		held, err := getGitCommitSigningConfiguration(r.Client)
		if err != nil {
			resp.Diagnostics.AddError("unable to load git commit signing configuration", err.Error())
			return
		}

		plan.AddCoAuthorTrailer = types.BoolValue(held.AddCoAuthorTrailer)
	}

	configuration, err := modifyGitCommitSigningConfiguration(r.Client, gitCommitSigningConfigurationRequest(nil, &plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create git commit signing configuration", err.Error())
		return
	}

	state := plan
	flattenGitCommitSigningConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *gitCommitSigningConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.GitCommitSigningConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := getGitCommitSigningConfiguration(r.Client)
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load git commit signing configuration", err.Error())
		return
	}

	flattenGitCommitSigningConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the flag and, when the plan changed what it names for a key, the
// key itself. Octopus leaves the key a request says nothing about alone, so a
// configuration that keeps naming the key it wrote is not sent one again, and a
// key that drops out of the configuration is sent to Octopus as the key to drop.
func (r *gitCommitSigningConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.GitCommitSigningConfigurationResourceDescription)

	var plan schemas.GitCommitSigningConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state schemas.GitCommitSigningConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := modifyGitCommitSigningConfiguration(r.Client, gitCommitSigningConfigurationRequest(&state, &plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to update git commit signing configuration", err.Error())
		return
	}

	next := plan
	flattenGitCommitSigningConfiguration(configuration, &next)

	resp.Diagnostics.Append(resp.State.Set(ctx, &next)...)
}

// Delete leaves the configuration alone, because Octopus offers no way of
// removing it: the instance keeps the flag and the key this resource wrote until
// something else writes them, which is why the key is reported as held by an
// instance a configuration of this type was destroyed on.
func (r *gitCommitSigningConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.GitCommitSigningConfigurationResourceDescription)
}

// gitCommitSigningConfiguration is the GitCommitConfigurationResource the git
// commit signing endpoints read and write. The resource is a singleton addressed
// by a fixed ID rather than one Octopus allocates - the document it stores is
// reported without one - and it is system wide, so unlike most Octopus documents
// it belongs to no space.
//
// Everything but the flag and the key is read as a pointer because Octopus
// answers a property it holds nothing for as null, which a resource has to tell
// apart from a property holding a value of its own: the details of a key are
// reported only while a key is held, and the expiry of a key is reported only
// while that key expires.
type gitCommitSigningConfiguration struct {
	AddCoAuthorTrailer bool                            `json:"AddCoAuthorTrailer"`
	Algorithm          *string                         `json:"Algorithm,omitempty"`
	CommitterEmail     *string                         `json:"CommitterEmail,omitempty"`
	CommitterName      *string                         `json:"CommitterName,omitempty"`
	Created            *string                         `json:"Created,omitempty"`
	Expires            *string                         `json:"Expires,omitempty"`
	HasSigningKey      bool                            `json:"HasSigningKey"`
	KeyID              *string                         `json:"KeyId,omitempty"`
	KeyLength          *int                            `json:"KeyLength,omitempty"`
	SigningKey         *gitCommitSigningSensitiveValue `json:"SigningKey,omitempty"`
}

// gitCommitSigningSensitiveValue is the SensitiveValue Octopus reads a private
// signing key from. It never reports a key back, and what it does with a request
// depends on the pair it reads: a value to store replaces the key, a request
// naming a value of no value at all drops the key, and a request naming nothing
// leaves the key alone.
type gitCommitSigningSensitiveValue struct {
	HasValue bool    `json:"HasValue"`
	NewValue *string `json:"NewValue,omitempty"`
}

func gitCommitSigningConfigurationPath() string {
	return "/api/configuration/git-commit-signing"
}

// getGitCommitSigningConfiguration reads the git commit signing configuration of
// the instance, which Octopus answers whether or not a key has ever been written
// to it.
func getGitCommitSigningConfiguration(client newclient.Client) (*gitCommitSigningConfiguration, error) {
	return newclient.Get[gitCommitSigningConfiguration](client.HttpSession(), gitCommitSigningConfigurationPath())
}

// modifyGitCommitSigningConfiguration writes the configuration. Octopus always
// writes the flag a request names because it requires one, and does with the key
// of a request exactly what the pair it carries asks for.
func modifyGitCommitSigningConfiguration(client newclient.Client, configuration *gitCommitSigningConfiguration) (*gitCommitSigningConfiguration, error) {
	return newclient.Put[gitCommitSigningConfiguration](client.HttpSession(), gitCommitSigningConfigurationPath(), configuration)
}

// gitCommitSigningConfigurationRequest composes the configuration a write makes.
// The state is what the resource held before the write and the plan is what it
// asks for afterwards, which is how a key that drops out of a configuration is
// told to Octopus as the key to drop rather than as nothing at all, which would
// leave the key of the instance where it is.
func gitCommitSigningConfigurationRequest(state *schemas.GitCommitSigningConfigurationResourceModel, plan *schemas.GitCommitSigningConfigurationResourceModel) *gitCommitSigningConfiguration {
	configuration := &gitCommitSigningConfiguration{
		AddCoAuthorTrailer: plan.AddCoAuthorTrailer.ValueBool(),
	}

	if plan.SigningKey.IsNull() || plan.SigningKey.IsUnknown() {
		// A key this resource wrote and a configuration no longer names is one
		// the user asked to drop, which Octopus does for a request naming a key
		// of no value at all.
		if state != nil && !state.SigningKey.IsNull() {
			configuration.SigningKey = &gitCommitSigningSensitiveValue{}
		}

		return configuration
	}

	value := plan.SigningKey.ValueString()

	// Octopus reads an empty private key as a key it cannot use and refuses it,
	// so an empty value is taken for what it asks for, which is the key of the
	// instance gone.
	if value == "" {
		configuration.SigningKey = &gitCommitSigningSensitiveValue{}
		return configuration
	}

	configuration.SigningKey = &gitCommitSigningSensitiveValue{HasValue: true, NewValue: &value}

	return configuration
}

// flattenGitCommitSigningConfiguration copies what Octopus reports into a
// resource model. The private key is left exactly as the model holds it, because
// Octopus never reports one.
func flattenGitCommitSigningConfiguration(configuration *gitCommitSigningConfiguration, model *schemas.GitCommitSigningConfigurationResourceModel) {
	model.ID = types.StringValue(schemas.GitCommitSigningConfigurationID)
	model.AddCoAuthorTrailer = types.BoolValue(configuration.AddCoAuthorTrailer)
	model.Algorithm = gitCommitSigningStringValueFromAPI(configuration.Algorithm)
	model.CommitterEmail = gitCommitSigningStringValueFromAPI(configuration.CommitterEmail)
	model.CommitterName = gitCommitSigningStringValueFromAPI(configuration.CommitterName)
	model.Created = gitCommitSigningStringValueFromAPI(configuration.Created)
	model.Expires = gitCommitSigningStringValueFromAPI(configuration.Expires)
	model.HasSigningKey = types.BoolValue(configuration.HasSigningKey)
	model.KeyID = gitCommitSigningStringValueFromAPI(configuration.KeyID)
	model.KeyLength = gitCommitSigningIntValueFromAPI(configuration.KeyLength)
}

// flattenGitCommitSigningConfigurationDataSource copies what Octopus reports into
// the model of a data source, which holds no private key because Octopus reports
// none.
func flattenGitCommitSigningConfigurationDataSource(configuration *gitCommitSigningConfiguration) schemas.GitCommitSigningConfigurationDataSourceModel {
	return schemas.GitCommitSigningConfigurationDataSourceModel{
		ID:                 types.StringValue(schemas.GitCommitSigningConfigurationID),
		AddCoAuthorTrailer: types.BoolValue(configuration.AddCoAuthorTrailer),
		Algorithm:          gitCommitSigningStringValueFromAPI(configuration.Algorithm),
		CommitterEmail:     gitCommitSigningStringValueFromAPI(configuration.CommitterEmail),
		CommitterName:      gitCommitSigningStringValueFromAPI(configuration.CommitterName),
		Created:            gitCommitSigningStringValueFromAPI(configuration.Created),
		Expires:            gitCommitSigningStringValueFromAPI(configuration.Expires),
		HasSigningKey:      types.BoolValue(configuration.HasSigningKey),
		KeyID:              gitCommitSigningStringValueFromAPI(configuration.KeyID),
		KeyLength:          gitCommitSigningIntValueFromAPI(configuration.KeyLength),
	}
}

// gitCommitSigningStringValueFromAPI reads a string Octopus reported, answering
// null for the nil it reports for a property that holds nothing.
func gitCommitSigningStringValueFromAPI(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}

	return types.StringValue(*value)
}

// gitCommitSigningIntValueFromAPI reads a number Octopus reported, answering null
// for the nil it reports for a property that holds nothing.
func gitCommitSigningIntValueFromAPI(value *int) types.Int64 {
	if value == nil {
		return types.Int64Null()
	}

	return types.Int64Value(int64(*value))
}
