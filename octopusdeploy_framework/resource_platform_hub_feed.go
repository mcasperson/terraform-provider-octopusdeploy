package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type platformHubFeedResource struct {
	*Config
}

var _ resource.Resource = &platformHubFeedResource{}
var _ resource.ResourceWithImportState = &platformHubFeedResource{}

func NewPlatformHubFeedResource() resource.Resource {
	return &platformHubFeedResource{}
}

func (r *platformHubFeedResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubFeedResourceName)
}

func (r *platformHubFeedResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubFeedSchema{}.GetResourceSchema()
}

func (r *platformHubFeedResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState takes the ID Octopus gave the feed. The imported state carries no
// password, secret key or service account key because Octopus never reports any
// of them, which is why the acceptance tests exclude them when they compare an
// import with the state a create produced.
func (r *platformHubFeedResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *platformHubFeedResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.PlatformHubFeedResourceDescription)

	var plan schemas.PlatformHubFeedResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := createPlatformHubFeed(r.Client, platformHubFeedRequestFromPlan(plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create Platform Hub feed", err.Error())
		return
	}

	// The plan is the starting point of the state because Octopus answers with
	// only the properties its feed type reads, and everything a feed type leaves
	// out is kept as the configuration asked for it.
	state := plan
	flattenPlatformHubFeed(feed, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *platformHubFeedResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubFeedResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := getPlatformHubFeed(r.Client, state.GetID())
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load Platform Hub feed", err.Error())
		return
	}

	flattenPlatformHubFeed(feed, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *platformHubFeedResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.PlatformHubFeedResourceDescription)

	var plan schemas.PlatformHubFeedResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := updatePlatformHubFeed(r.Client, plan.GetID(), platformHubFeedRequestFromPlan(plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to update Platform Hub feed", err.Error())
		return
	}

	state := plan
	flattenPlatformHubFeed(feed, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *platformHubFeedResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.PlatformHubFeedResourceDescription)

	var state schemas.PlatformHubFeedResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deletePlatformHubFeed(r.Client, state.GetID()); err != nil {
		resp.Diagnostics.AddError("unable to delete Platform Hub feed", err.Error())
	}
}

// platformHubFeed is the PlatformHubFeedResource the Platform Hub feed endpoints
// answer with, which carries the properties of every feed type the Platform Hub
// creates. Feeds are system wide, so unlike most Octopus documents one belongs to
// no space.
//
// The properties a feed type may not answer for are pointers so that an answer
// Octopus left out can be told from the zero value it would otherwise report: a
// NuGet feed reports enhanced mode, an S3 bucket reports its credentials, and
// neither is present for the other.
type platformHubFeed struct {
	ID                                string                             `json:"Id,omitempty"`
	Name                              string                             `json:"Name"`
	Slug                              string                             `json:"Slug,omitempty"`
	FeedType                          string                             `json:"FeedType"`
	FeedUri                           string                             `json:"FeedUri,omitempty"`
	Username                          string                             `json:"Username,omitempty"`
	Password                          *platformHubSensitiveValue         `json:"Password"`
	PackageAcquisitionLocationOptions []string                           `json:"PackageAcquisitionLocationOptions,omitempty"`
	DownloadAttempts                  *int                               `json:"DownloadAttempts"`
	DownloadRetryBackoffSeconds       *int                               `json:"DownloadRetryBackoffSeconds"`
	ApiVersion                        string                             `json:"ApiVersion,omitempty"`
	RegistryPath                      string                             `json:"RegistryPath,omitempty"`
	AccessKey                         string                             `json:"AccessKey,omitempty"`
	SecretKey                         *platformHubSensitiveValue         `json:"SecretKey"`
	Region                            string                             `json:"Region,omitempty"`
	UseMachineCredentials             *bool                              `json:"UseMachineCredentials"`
	EnhancedMode                      *bool                              `json:"EnhancedMode"`
	LayoutRegex                       string                             `json:"LayoutRegex,omitempty"`
	Repository                        string                             `json:"Repository,omitempty"`
	Project                           string                             `json:"Project,omitempty"`
	UseServiceAccountKey              *bool                              `json:"UseServiceAccountKey"`
	ServiceAccountJsonKey             *platformHubSensitiveValue         `json:"ServiceAccountJsonKey"`
	OidcAuthentication                *platformHubFeedOidcAuthentication `json:"OidcAuthentication,omitempty"`
}

// platformHubFeedOidcAuthentication is the workload identity a feed of a cloud
// provider authenticates with. Octopus reads the properties of the feed type it
// was asked for, fills defaults for the ones that have them, and reports the set
// for the feed types that support workload identity even when a feed has none.
type platformHubFeedOidcAuthentication struct {
	SessionDuration string   `json:"SessionDuration"`
	Audience        string   `json:"Audience"`
	SubjectKeys     []string `json:"SubjectKeys"`
	RoleArn         string   `json:"RoleArn"`
	ClientId        string   `json:"ClientId"`
	TenantId        string   `json:"TenantId"`
}

func platformHubFeedsPath() string {
	return "/api/platformhub/feeds"
}

// platformHubFeedPath addresses one feed. Octopus allocates the ID, so it needs
// no escaping.
func platformHubFeedPath(id string) string {
	return fmt.Sprintf("%s/%s", platformHubFeedsPath(), id)
}

func createPlatformHubFeed(client newclient.Client, request *platformHubFeed) (*platformHubFeed, error) {
	return newclient.Post[platformHubFeed](client.HttpSession(), platformHubFeedsPath(), request)
}

func getPlatformHubFeed(client newclient.Client, id string) (*platformHubFeed, error) {
	return newclient.Get[platformHubFeed](client.HttpSession(), platformHubFeedPath(id))
}

func updatePlatformHubFeed(client newclient.Client, id string, request *platformHubFeed) (*platformHubFeed, error) {
	return newclient.Put[platformHubFeed](client.HttpSession(), platformHubFeedPath(id), request)
}

// deletePlatformHubFeed removes a feed. A feed Octopus no longer holds is not an
// error here because Terraform calls delete for a resource that another process
// has already removed.
func deletePlatformHubFeed(client newclient.Client, id string) error {
	err := newclient.Delete(client.HttpSession(), platformHubFeedPath(id))
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			return nil
		}

		return err
	}

	return nil
}

// platformHubFeedRequestFromPlan describes a feed as the create and the modify
// endpoints take it. The slug is omitted when the configuration leaves it out so
// that Octopus derives it from the name, and an empty one would ask Octopus to
// derive a slug from nothing.
//
// The package acquisition location options are left out because the endpoints
// ignore what they are given for them and answer with the places the feed type
// supports, so sending them would only suggest that they are read.
//
// The sensitive values are always sent. Octopus reads HasValue as the action it
// performs: it stores the value when HasValue is true and clears what it holds
// when HasValue is false, which is what a configuration that has stopped naming
// a credential asks for.
func platformHubFeedRequestFromPlan(plan schemas.PlatformHubFeedResourceModel) *platformHubFeed {
	downloadAttempts := int(plan.DownloadAttempts.ValueInt64())
	downloadRetryBackoffSeconds := int(plan.DownloadRetryBackoffSeconds.ValueInt64())
	useMachineCredentials := plan.UseMachineCredentials.ValueBool()
	enhancedMode := plan.EnhancedMode.ValueBool()
	useServiceAccountKey := plan.UseServiceAccountKey.ValueBool()

	return &platformHubFeed{
		ID:                          plan.GetID(),
		Name:                        plan.Name.ValueString(),
		Slug:                        plan.Slug.ValueString(),
		FeedType:                    plan.FeedType.ValueString(),
		FeedUri:                     plan.FeedUri.ValueString(),
		Username:                    plan.Username.ValueString(),
		Password:                    platformHubSensitiveValueFromString(plan.Password),
		DownloadAttempts:            &downloadAttempts,
		DownloadRetryBackoffSeconds: &downloadRetryBackoffSeconds,
		ApiVersion:                  plan.ApiVersion.ValueString(),
		RegistryPath:                plan.RegistryPath.ValueString(),
		AccessKey:                   plan.AccessKey.ValueString(),
		SecretKey:                   platformHubSensitiveValueFromString(plan.SecretKey),
		Region:                      plan.Region.ValueString(),
		UseMachineCredentials:       &useMachineCredentials,
		EnhancedMode:                &enhancedMode,
		LayoutRegex:                 plan.LayoutRegex.ValueString(),
		Repository:                  plan.Repository.ValueString(),
		Project:                     plan.Project.ValueString(),
		UseServiceAccountKey:        &useServiceAccountKey,
		ServiceAccountJsonKey:       platformHubSensitiveValueFromString(plan.ServiceAccountJsonKey),
		OidcAuthentication:          platformHubFeedOidcAuthenticationFromModel(plan.OidcAuthentication),
	}
}

func platformHubFeedOidcAuthenticationFromModel(model *schemas.PlatformHubFeedOidcAuthenticationResourceModel) *platformHubFeedOidcAuthentication {
	if model == nil {
		return nil
	}

	return &platformHubFeedOidcAuthentication{
		SessionDuration: model.SessionDuration.ValueString(),
		Audience:        model.Audience.ValueString(),
		SubjectKeys:     util.ExpandStringList(model.SubjectKeys),
		RoleArn:         model.RoleArn.ValueString(),
		ClientId:        model.ClientId.ValueString(),
		TenantId:        model.TenantId.ValueString(),
	}
}

// platformHubSensitiveValueFromString asks Octopus to store a credential when
// the configuration names one, and to clear the one it holds when it does not.
func platformHubSensitiveValueFromString(value types.String) *platformHubSensitiveValue {
	if value.IsNull() || value.IsUnknown() || value.ValueString() == "" {
		return &platformHubSensitiveValue{HasValue: false}
	}

	return &platformHubSensitiveValue{HasValue: true, NewValue: value.ValueString()}
}

// flattenPlatformHubFeed copies a feed read from the API over a model that holds
// the plan or the state of the resource.
//
// Octopus answers with only the properties its feed type reads: an elastic
// container registry reports its credentials and no download policy, a Helm
// chart repository reports neither, and a container registry in Azure reports an
// empty set of workload identity properties for a feed that does not
// authenticate that way. A property Octopus left out therefore keeps the value
// the configuration asked for, which is also what lets a credential Octopus
// never reports stay in state.
//
// The package acquisition location options are the exception: Octopus answers
// them with the places the feed type can acquire a package to whatever the
// request asked for, so the answer is the only value that can be reported
// without contradicting the API.
func flattenPlatformHubFeed(feed *platformHubFeed, model *schemas.PlatformHubFeedResourceModel) {
	attempts := schemas.DownloadAttemptsOrDefault(intValue(feed.DownloadAttempts))
	backoff := schemas.DownloadRetryBackoffSecondsOrDefault(intValue(feed.DownloadRetryBackoffSeconds))

	model.ID = types.StringValue(feed.ID)
	model.Name = types.StringValue(feed.Name)
	model.FeedType = types.StringValue(feed.FeedType)
	model.Slug = platformHubFeedPreservedString(feed.Slug, model.Slug)
	model.FeedUri = platformHubFeedPreservedString(feed.FeedUri, model.FeedUri)
	model.Username = platformHubFeedPreservedString(feed.Username, model.Username)
	model.ApiVersion = platformHubFeedPreservedString(feed.ApiVersion, model.ApiVersion)
	model.RegistryPath = platformHubFeedPreservedString(feed.RegistryPath, model.RegistryPath)
	model.AccessKey = platformHubFeedPreservedString(feed.AccessKey, model.AccessKey)
	model.Region = platformHubFeedPreservedString(feed.Region, model.Region)
	model.LayoutRegex = platformHubFeedPreservedString(feed.LayoutRegex, model.LayoutRegex)
	model.Repository = platformHubFeedPreservedString(feed.Repository, model.Repository)
	model.Project = platformHubFeedPreservedString(feed.Project, model.Project)
	model.DownloadAttempts = types.Int64Value(int64(attempts))
	model.DownloadRetryBackoffSeconds = types.Int64Value(int64(backoff))
	model.UseMachineCredentials = types.BoolValue(boolValue(feed.UseMachineCredentials, model.UseMachineCredentials))
	model.EnhancedMode = types.BoolValue(boolValue(feed.EnhancedMode, model.EnhancedMode))
	model.UseServiceAccountKey = types.BoolValue(boolValue(feed.UseServiceAccountKey, model.UseServiceAccountKey))
	model.OidcAuthentication = flattenPlatformHubFeedOidcAuthentication(feed.OidcAuthentication, model.OidcAuthentication)
	model.PackageAcquisitionLocationOptions = util.FlattenStringList(feed.PackageAcquisitionLocationOptions)
}

// flattenPlatformHubFeedOidcAuthentication reports the workload identity of a
// feed. Octopus answers with a set of empty properties for the feed types that
// support workload identity but hold none, which is reported as no workload
// identity at all so that a configuration that left the block out matches it.
func flattenPlatformHubFeedOidcAuthentication(api *platformHubFeedOidcAuthentication, model *schemas.PlatformHubFeedOidcAuthenticationResourceModel) *schemas.PlatformHubFeedOidcAuthenticationResourceModel {
	if api == nil || isEmptyPlatformHubFeedOidcAuthentication(api) {
		if model == nil {
			return nil
		}

		// A configuration that names a workload identity for a feed type that
		// ignores it keeps what it asked for, because Octopus reports nothing to
		// take its place.
		return keepKnownPlatformHubFeedOidcAuthentication(model)
	}

	if model == nil {
		model = &schemas.PlatformHubFeedOidcAuthenticationResourceModel{}
	}

	return &schemas.PlatformHubFeedOidcAuthenticationResourceModel{
		Audience:        platformHubFeedPreservedString(api.Audience, model.Audience),
		SessionDuration: platformHubFeedPreservedString(api.SessionDuration, model.SessionDuration),
		RoleArn:         platformHubFeedPreservedString(api.RoleArn, model.RoleArn),
		ClientId:        platformHubFeedPreservedString(api.ClientId, model.ClientId),
		TenantId:        platformHubFeedPreservedString(api.TenantId, model.TenantId),
		SubjectKeys:     platformHubFeedPreservedList(api.SubjectKeys, model.SubjectKeys),
	}
}

// isEmptyPlatformHubFeedOidcAuthentication reports the set of empty properties
// Octopus answers with for a feed that does not authenticate with a workload
// identity, which it reports even though the feed has none.
func isEmptyPlatformHubFeedOidcAuthentication(api *platformHubFeedOidcAuthentication) bool {
	return api.SessionDuration == "" &&
		api.Audience == "" &&
		api.RoleArn == "" &&
		api.ClientId == "" &&
		api.TenantId == "" &&
		len(api.SubjectKeys) == 0
}

// keepKnownPlatformHubFeedOidcAuthentication drops the properties of a
// configured workload identity that are still unknown, because a Terraform state
// may not hold an unknown value.
func keepKnownPlatformHubFeedOidcAuthentication(model *schemas.PlatformHubFeedOidcAuthenticationResourceModel) *schemas.PlatformHubFeedOidcAuthenticationResourceModel {
	return &schemas.PlatformHubFeedOidcAuthenticationResourceModel{
		Audience:        platformHubFeedKnownString(model.Audience),
		SessionDuration: platformHubFeedKnownString(model.SessionDuration),
		RoleArn:         platformHubFeedKnownString(model.RoleArn),
		ClientId:        platformHubFeedKnownString(model.ClientId),
		TenantId:        platformHubFeedKnownString(model.TenantId),
		SubjectKeys:     platformHubFeedPreservedList(nil, model.SubjectKeys),
	}
}

// platformHubFeedPreservedString reports the value Octopus answered with when it
// answered with one, and the value the plan or the state holds when that value
// is known, because a Terraform state may not hold an unknown value.
func platformHubFeedPreservedString(value string, current types.String) types.String {
	if value != "" {
		return types.StringValue(value)
	}

	return platformHubFeedKnownString(current)
}

func platformHubFeedKnownString(value types.String) types.String {
	if value.IsNull() || value.IsUnknown() {
		return types.StringNull()
	}

	return value
}

// platformHubFeedPreservedList is the list counterpart of
// platformHubFeedPreservedString. Octopus reports no subject keys for a feed that
// has none, which is reported as an absent attribute rather than an empty list so
// that a configuration that left it out matches it.
func platformHubFeedPreservedList(values []string, current types.List) types.List {
	if len(values) > 0 {
		return util.FlattenStringList(values)
	}

	if current.IsNull() || current.IsUnknown() {
		return types.ListNull(types.StringType)
	}

	return current
}

func intValue(value *int) int {
	if value == nil {
		return 0
	}

	return *value
}

func boolValue(value *bool, current types.Bool) bool {
	if value != nil {
		return *value
	}

	if current.IsNull() || current.IsUnknown() {
		return false
	}

	return current.ValueBool()
}

// flattenPlatformHubFeedForDataSource describes a feed as an element of the list
// the data source exposes. The password, the secret key and the service account
// key are left out because Octopus reports only whether a feed has them.
func flattenPlatformHubFeedForDataSource(feed *platformHubFeed) (attr.Value, diag.Diagnostics) {
	oidcAuthentication := flattenPlatformHubFeedOidcAuthentication(feed.OidcAuthentication, nil)

	var oidcAuthenticationValue attr.Value = types.ObjectNull(schemas.PlatformHubFeedOidcAuthenticationObjectType())
	if oidcAuthentication != nil {
		oidcAuthenticationValue = platformHubFeedOidcAuthenticationValueFromModel(oidcAuthentication)
	}

	value, diags := types.ObjectValue(schemas.PlatformHubFeedObjectType(), map[string]attr.Value{
		"access_key":                           platformHubFeedPreservedString(feed.AccessKey, types.StringNull()),
		"api_version":                          platformHubFeedPreservedString(feed.ApiVersion, types.StringNull()),
		"download_attempts":                    types.Int64Value(int64(schemas.DownloadAttemptsOrDefault(intValue(feed.DownloadAttempts)))),
		"download_retry_backoff_seconds":       types.Int64Value(int64(schemas.DownloadRetryBackoffSecondsOrDefault(intValue(feed.DownloadRetryBackoffSeconds)))),
		"enhanced_mode":                        types.BoolValue(boolValue(feed.EnhancedMode, types.BoolNull())),
		"feed_type":                            types.StringValue(feed.FeedType),
		"feed_uri":                             platformHubFeedPreservedString(feed.FeedUri, types.StringNull()),
		"id":                                   types.StringValue(feed.ID),
		"layout_regex":                         platformHubFeedPreservedString(feed.LayoutRegex, types.StringNull()),
		"name":                                 types.StringValue(feed.Name),
		"oidc_authentication":                  oidcAuthenticationValue,
		"package_acquisition_location_options": util.FlattenStringList(feed.PackageAcquisitionLocationOptions),
		"project":                              platformHubFeedPreservedString(feed.Project, types.StringNull()),
		"region":                               platformHubFeedPreservedString(feed.Region, types.StringNull()),
		"registry_path":                        platformHubFeedPreservedString(feed.RegistryPath, types.StringNull()),
		"repository":                           platformHubFeedPreservedString(feed.Repository, types.StringNull()),
		"slug":                                 platformHubFeedPreservedString(feed.Slug, types.StringNull()),
		"use_machine_credentials":              types.BoolValue(boolValue(feed.UseMachineCredentials, types.BoolNull())),
		"use_service_account_key":              types.BoolValue(boolValue(feed.UseServiceAccountKey, types.BoolNull())),
		"username":                             platformHubFeedPreservedString(feed.Username, types.StringNull()),
	})

	return value, diags
}

func platformHubFeedOidcAuthenticationValueFromModel(model *schemas.PlatformHubFeedOidcAuthenticationResourceModel) attr.Value {
	return types.ObjectValueMust(schemas.PlatformHubFeedOidcAuthenticationObjectType(), map[string]attr.Value{
		"audience":         platformHubFeedKnownString(model.Audience),
		"client_id":        platformHubFeedKnownString(model.ClientId),
		"role_arn":         platformHubFeedKnownString(model.RoleArn),
		"session_duration": platformHubFeedKnownString(model.SessionDuration),
		"subject_keys":     platformHubFeedPreservedList(nil, model.SubjectKeys),
		"tenant_id":        platformHubFeedKnownString(model.TenantId),
	})
}
