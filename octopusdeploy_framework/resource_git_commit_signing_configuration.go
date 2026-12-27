package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type gitCommitSigningConfigurationResource struct {
	*Config
}

var _ resource.Resource = &gitCommitSigningConfigurationResource{}
var _ resource.ResourceWithModifyPlan = &gitCommitSigningConfigurationResource{}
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

// ImportState refuses an ID this resource is not addressed by. Octopus keeps one
// git commit signing configuration per instance and addresses it by its route
// rather than by an ID it allocates, so an import names a fixed ID, and an ID of
// another shape - a key ID, a space ID, a typo - would silently adopt the
// singleton and manage a configuration the user never named.
func (r *gitCommitSigningConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != schemas.GitCommitSigningConfigurationID {
		resp.Diagnostics.AddError("unexpected ID for git commit signing configuration",
			fmt.Sprintf("There is only one git commit signing configuration per Octopus Server, and Octopus addresses it by its route rather than by an ID it allocates. Import it with the ID %q.", schemas.GitCommitSigningConfigurationID))
		return
	}

	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan warns about the signing key and the trailer flag a create is about
// to replace or clear.
//
// Octopus keeps one git commit signing configuration per instance and replaces
// the key with every write that names one and the flag with every write it
// accepts, so the first apply of a resource writes over whatever the portal or
// another client last wrote, with nothing in the plan saying so - the plan of a
// new resource holds the configuration's values, not the ones the instance
// already holds. Octopus never reports a private key, so the plan cannot say
// whether the key it writes is the key the instance already holds, and the
// warning says so. An update plans against the state, which holds what the
// instance holds, so its changes are already visible and need no warning.
func (r *gitCommitSigningConfigurationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || !req.State.Raw.IsNull() || r.Config == nil {
		return
	}

	held, err := getGitCommitSigningConfiguration(r.Client)
	if err != nil {
		// The apply reports a server it cannot reach, so a read failure
		// here must not fail the plan.
		tflog.Debug(ctx, "unable to look for the git commit signing configuration the instance holds: "+err.Error())
		return
	}

	var key types.String
	var trailer types.Bool
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("signing_key"), &key)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("add_co_author_trailer"), &trailer)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var cleared, replaced []string

	if held.HasSigningKey && !key.IsUnknown() {
		switch {
		case key.IsNull():
			// The plan names no key, so the instance keeps the one it
			// holds, which is what the configuration asks for.
		case schemas.NormalizeGitCommitSigningKey(key.ValueString()) == "":
			cleared = append(cleared, "signing_key")
		default:
			replaced = append(replaced, "signing_key")
		}
	}

	// A planned flag that is not known cannot be compared, and one that names
	// the flag the instance holds changes nothing about it.
	if !trailer.IsUnknown() && !trailer.IsNull() && trailer.ValueBool() != held.AddCoAuthorTrailer {
		replaced = append(replaced, "add_co_author_trailer")
	}

	if len(cleared) == 0 && len(replaced) == 0 {
		return
	}

	var action string
	switch {
	case len(cleared) > 0 && len(replaced) > 0:
		action = fmt.Sprintf("clear %s and replace %s", strings.Join(cleared, ", "), strings.Join(replaced, ", "))
	case len(cleared) > 0:
		action = fmt.Sprintf("clear %s", strings.Join(cleared, ", "))
	default:
		action = fmt.Sprintf("replace %s", strings.Join(replaced, ", "))
	}

	resp.Diagnostics.AddWarning("Octopus already holds a git commit signing configuration",
		fmt.Sprintf("This Octopus Server holds values this resource does not manage yet, and the plan will %s. Octopus replaces the signing key with every write that names one and never reports a key back, so the plan cannot say whether the key it writes is the key the instance already holds, and it replaces the trailer flag with every write it accepts. Name every value you want the instance to keep in the resource, or leave the values out to let the instance keep them.", action))
}

func (r *gitCommitSigningConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.GitCommitSigningConfigurationResourceDescription)

	var plan schemas.GitCommitSigningConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	trailer, err := gitCommitSigningTrailerFlag(r.Client, &plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to load git commit signing configuration", err.Error())
		return
	}

	plan.AddCoAuthorTrailer = types.BoolValue(trailer)

	configuration, err := modifyGitCommitSigningConfiguration(r.Client, gitCommitSigningConfigurationRequest(nil, &plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create git commit signing configuration", err.Error())
		return
	}

	state := plan
	flattenGitCommitSigningConfiguration(configuration, &state)

	if summary, detail, ok := gitCommitSigningExpiredKeyWarning(configuration); ok {
		resp.Diagnostics.AddWarning(summary, detail)
	}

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

	if summary, detail, ok := gitCommitSigningExpiredKeyWarning(configuration); ok {
		resp.Diagnostics.AddWarning(summary, detail)
	}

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

	// An update this resource makes for another attribute plans the flag a
	// configuration leaves out as unknown, and a flag that is unknown carries
	// no value of its own, so the flag the instance holds is the one this
	// write carries rather than a default of the provider's own.
	trailer, err := gitCommitSigningTrailerFlag(r.Client, &plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to load git commit signing configuration", err.Error())
		return
	}

	plan.AddCoAuthorTrailer = types.BoolValue(trailer)

	configuration, err := modifyGitCommitSigningConfiguration(r.Client, gitCommitSigningConfigurationRequest(&state, &plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to update git commit signing configuration", err.Error())
		return
	}

	next := plan
	flattenGitCommitSigningConfiguration(configuration, &next)

	if summary, detail, ok := gitCommitSigningExpiredKeyWarning(configuration); ok {
		resp.Diagnostics.AddWarning(summary, detail)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &next)...)
}

// Delete drops the signing key this resource wrote, leaving the trailer flag the
// instance holds in place, because a private key left installed by a resource
// that no longer manages it outlives every configuration that meant to protect
// it. A key the instance holds that this resource never wrote is one it was
// told nothing about, so it is left exactly where it is and reported.
func (r *gitCommitSigningConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.GitCommitSigningConfigurationResourceDescription)

	var state schemas.GitCommitSigningConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	held, err := getGitCommitSigningConfiguration(r.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load git commit signing configuration", err.Error())
		return
	}

	if schemas.NormalizeGitCommitSigningKey(state.SigningKey.ValueString()) == "" {
		// This resource wrote no key, so it drops none: the instance keeps
		// whatever key it holds, which is reported rather than removed.
		if held.HasSigningKey {
			resp.Diagnostics.AddWarning("Octopus holds a signing key this resource did not write",
				"Destroying this resource leaves the signing key of this Octopus Server in place, because this resource never wrote it. Remove it from the web interface, or write this resource with the key it should hold and destroy it again, to drop it.")
		}

		return
	}

	// The key is dropped by the request Octopus reads a key of no value at
	// all from, which is also how a configuration that stops naming a key
	// drops it. The flag is written back the way the instance holds it,
	// because Octopus requires one with every request it accepts and this
	// resource is told nothing of a flag it should change.
	if _, err := modifyGitCommitSigningConfiguration(r.Client, &gitCommitSigningConfiguration{
		AddCoAuthorTrailer: held.AddCoAuthorTrailer,
		SigningKey:         &gitCommitSigningSensitiveValue{},
	}); err != nil {
		resp.Diagnostics.AddError("unable to drop the signing key this resource wrote", err.Error())
		return
	}
}

// gitCommitSigningTrailerFlag answers the trailer flag a write carries. Octopus
// requires a value for the flag with every request it accepts, and a
// configuration naming none asks for no change to it, so the flag the instance
// already holds is the one such a write carries rather than a default of the
// provider's own.
func gitCommitSigningTrailerFlag(client newclient.Client, plan *schemas.GitCommitSigningConfigurationResourceModel) (bool, error) {
	if !plan.AddCoAuthorTrailer.IsNull() && !plan.AddCoAuthorTrailer.IsUnknown() {
		return plan.AddCoAuthorTrailer.ValueBool(), nil
	}

	held, err := getGitCommitSigningConfiguration(client)
	if err != nil {
		return false, err
	}

	return held.AddCoAuthorTrailer, nil
}

// gitCommitSigningExpiredKeyWarning answers a warning for a key Octopus reports
// as expired. Octopus accepts a key whose expiry has passed and stores it, and
// signs with it, but it refuses to write a commit back to version control while
// it holds one: every such commit fails with "PGP signing key has expired.
// Please update the commit signing private key or disable git commit signing."
// A key that never expires and an instance that holds no key are both reported
// with no expiry, and neither is warned about.
func gitCommitSigningExpiredKeyWarning(configuration *gitCommitSigningConfiguration) (string, string, bool) {
	if configuration.Expires == nil || *configuration.Expires == "" {
		return "", "", false
	}

	var expires time.Time
	var err error
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05.000-07:00"} {
		if expires, err = time.Parse(layout, *configuration.Expires); err == nil {
			break
		}
	}

	if err != nil || !expires.Before(time.Now()) {
		return "", "", false
	}

	return "The signing key of this Octopus Server has expired",
		fmt.Sprintf("Octopus holds a signing key that expired at %s. It signs its commits with it, but it fails every commit it writes back to version control while it holds an expired key, with \"PGP signing key has expired. Please update the commit signing private key or disable git commit signing.\". Write a new key, or name an empty signing_key, to clear it.", *configuration.Expires),
		true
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

	// A byte order mark and the white space around the key are removed before
	// it is sent, because Octopus reads the key as ASCII and refuses a key
	// either of them hides the `-----BEGIN` line from. A key of nothing but
	// white space is an empty key after the removal, and an empty key is one
	// Octopus cannot use.
	value := schemas.NormalizeGitCommitSigningKey(plan.SigningKey.ValueString())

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
