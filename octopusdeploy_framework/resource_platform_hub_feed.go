package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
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
var _ resource.ResourceWithModifyPlan = &platformHubFeedResource{}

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

// ModifyPlan refuses the configurations the create and modify endpoints only
// refuse during an apply. A refused apply of a configuration that replaces the
// feed destroys the feed first and then leaves nothing behind, and a credential
// the server rejects is one the plan can already see is missing.
func (r *platformHubFeedResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var plan schemas.PlatformHubFeedResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	validatePlatformHubFeedPlan(plan, &resp.Diagnostics)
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
		if errors.IsNotFound(err) {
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

	request := platformHubFeedRequestFromPlan(plan)

	// The modify endpoint replaces the endpoint of an S3 bucket feed with the one
	// the request names, and this resource has no attribute for it, so an update
	// that named none would clear the endpoint a feed holds. The endpoint the feed
	// already holds is read back and sent with the update to keep it.
	if plan.FeedType.ValueString() == "S3" {
		existing, err := getPlatformHubFeed(r.Client, plan.GetID())
		if err != nil {
			resp.Diagnostics.AddError("unable to load Platform Hub feed", err.Error())
			return
		}

		request.Endpoint = existing.Endpoint
	}

	feed, err := updatePlatformHubFeed(r.Client, plan.GetID(), request)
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
	ID                                string                     `json:"Id,omitempty"`
	Name                              string                     `json:"Name"`
	Slug                              string                     `json:"Slug,omitempty"`
	FeedType                          string                     `json:"FeedType"`
	FeedUri                           string                     `json:"FeedUri,omitempty"`
	Username                          string                     `json:"Username,omitempty"`
	Password                          *platformHubSensitiveValue `json:"Password"`
	PackageAcquisitionLocationOptions []string                   `json:"PackageAcquisitionLocationOptions,omitempty"`
	DownloadAttempts                  *int                       `json:"DownloadAttempts"`
	DownloadRetryBackoffSeconds       *int                       `json:"DownloadRetryBackoffSeconds"`
	ApiVersion                        string                     `json:"ApiVersion,omitempty"`
	RegistryPath                      string                     `json:"RegistryPath,omitempty"`
	AccessKey                         string                     `json:"AccessKey,omitempty"`
	SecretKey                         *platformHubSensitiveValue `json:"SecretKey"`
	Region                            string                     `json:"Region,omitempty"`
	// Endpoint is the address of an S3-compatible service other than AWS, which
	// this resource has no attribute for. It is read back and sent with an update
	// of an S3 feed so that an update clears nothing a configuration does not name.
	Endpoint              string                             `json:"Endpoint,omitempty"`
	UseMachineCredentials *bool                              `json:"UseMachineCredentials"`
	EnhancedMode          *bool                              `json:"EnhancedMode"`
	LayoutRegex           string                             `json:"LayoutRegex,omitempty"`
	Repository            string                             `json:"Repository,omitempty"`
	Project               string                             `json:"Project,omitempty"`
	UseServiceAccountKey  *bool                              `json:"UseServiceAccountKey"`
	ServiceAccountJsonKey *platformHubSensitiveValue         `json:"ServiceAccountJsonKey"`
	OidcAuthentication    *platformHubFeedOidcAuthentication `json:"OidcAuthentication,omitempty"`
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
	if err != nil && !errors.IsNotFound(err) {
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

	accessKey := plan.AccessKey.ValueString()
	if plan.FeedType.ValueString() == "AwsElasticContainerRegistry" {
		// The create endpoint of an elastic container registry stores the access
		// key exactly as it is sent, while the modify endpoint trims it, so the
		// request sends the trimmed key to keep a create and a modify of the same
		// configuration storing the key AWS sees.
		accessKey = strings.TrimSpace(accessKey)
	}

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
		AccessKey:                   accessKey,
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
	// Octopus trims the surrounding white space from the address, the access key
	// and the user name of a feed as it reads them, and takes the trailing slash
	// of the address of an Artifactory generic feed, so the spelling the plan or
	// the state holds is kept when Octopus answers the same value without it.
	trimTrailingSlashes := feed.FeedType == "ArtifactoryGeneric"

	model.ID = types.StringValue(feed.ID)
	model.Name = types.StringValue(feed.Name)
	model.FeedType = types.StringValue(feed.FeedType)
	model.Slug = platformHubFeedPreservedString(feed.Slug, model.Slug)
	model.FeedUri = platformHubFeedPreservedStringTrimmed(feed.FeedUri, model.FeedUri, trimTrailingSlashes)
	model.Username = platformHubFeedPreservedStringTrimmed(feed.Username, model.Username, false)
	model.ApiVersion = platformHubFeedPreservedString(feed.ApiVersion, model.ApiVersion)
	model.RegistryPath = platformHubFeedPreservedString(feed.RegistryPath, model.RegistryPath)
	model.AccessKey = platformHubFeedPreservedStringTrimmed(feed.AccessKey, model.AccessKey, false)
	model.Region = platformHubFeedPreservedString(feed.Region, model.Region)
	model.LayoutRegex = platformHubFeedPreservedString(feed.LayoutRegex, model.LayoutRegex)
	model.Repository = platformHubFeedPreservedString(feed.Repository, model.Repository)
	model.Project = platformHubFeedPreservedString(feed.Project, model.Project)
	model.DownloadAttempts = types.Int64Value(platformHubFeedDownloadAttempts(feed.DownloadAttempts, model.DownloadAttempts))
	model.DownloadRetryBackoffSeconds = types.Int64Value(platformHubFeedDownloadRetryBackoffSeconds(feed.DownloadRetryBackoffSeconds, model.DownloadRetryBackoffSeconds))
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

// platformHubFeedPreservedStringTrimmed reports the value Octopus answered with,
// unless the plan or the state holds the same value with its surrounding white
// space removed from it, in which case the spelling the configuration holds is
// kept. Octopus trims white space from the address, the access key and the user
// name of a feed as it reads them, and answering with the trimmed value for a
// value that was only trimmed ends the apply with "Provider produced
// inconsistent result after apply". A configuration that changed the value beyond
// the white space is answered with what Octopus holds, so drift stays visible.
//
// The address of an Artifactory generic feed loses its trailing slash as well,
// so a configuration that ends in one is kept when only the slash is missing
// from the answer.
func platformHubFeedPreservedStringTrimmed(answered string, current types.String, trimTrailingSlashes bool) types.String {
	if answered == "" {
		return platformHubFeedPreservedString("", current)
	}

	if current.IsNull() || current.IsUnknown() {
		return types.StringValue(answered)
	}

	configured := current.ValueString()
	if strings.TrimSpace(answered) == strings.TrimSpace(configured) {
		return current
	}

	if trimTrailingSlashes &&
		strings.TrimRight(strings.TrimSpace(answered), "/") == strings.TrimRight(strings.TrimSpace(configured), "/") {
		return current
	}

	return types.StringValue(answered)
}

// platformHubFeedDownloadAttempts reports the number of download attempts of a
// feed. Octopus answers a download policy only for the feed types that have one,
// and a feed that has none keeps the value the plan or the state holds rather
// than being answered with a default the feed does not use.
func platformHubFeedDownloadAttempts(answered *int, current types.Int64) int64 {
	if answered == nil {
		if !current.IsNull() && !current.IsUnknown() {
			return current.ValueInt64()
		}

		return int64(schemas.DownloadAttemptsOrDefault(0))
	}

	return int64(schemas.DownloadAttemptsOrDefault(*answered))
}

// platformHubFeedDownloadRetryBackoffSeconds reports the back off between
// download attempts of a feed. A zero is a valid back off for the feed types
// that have a download policy, so it is reported as it is answered, and a feed
// type without a policy keeps the value the plan or the state holds.
func platformHubFeedDownloadRetryBackoffSeconds(answered *int, current types.Int64) int64 {
	if answered == nil {
		if !current.IsNull() && !current.IsUnknown() {
			return current.ValueInt64()
		}

		return int64(schemas.DownloadRetryBackoffSecondsOrDefault(0))
	}

	return int64(*answered)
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

func boolValue(value *bool, current types.Bool) bool {
	if value != nil {
		return *value
	}

	if current.IsNull() || current.IsUnknown() {
		return false
	}

	return current.ValueBool()
}

// platformHubFeedURITypes are the feed types the create and modify endpoints
// require a feed_uri for, and read it as an absolute URI.
var platformHubFeedURITypes = map[string]bool{
	"NuGet":                   true,
	"Docker":                  true,
	"Maven":                   true,
	"GitHub":                  true,
	"Helm":                    true,
	"ArtifactoryGeneric":      true,
	"Npm":                     true,
	"PyPi":                    true,
	"AzureContainerRegistry":  true,
	"GoogleContainerRegistry": true,
}

// validatePlatformHubFeedPlan refuses the configurations the create and modify
// endpoints answer with an error only during an apply. A configuration that
// replaces a feed is destroyed before the new one is created, so a refusal the
// plan can already see would leave nothing behind, and the credentials a feed
// type requires are values the configuration either names or does not.
//
// The checks mirror the message contracts of the endpoints: a required property
// is reported as "The <Name> field is required.", a value outside a range as
// "The field <Name> must be between <minimum> and <maximum>.", and a URI that
// cannot be read as "The Feed URL must be a valid URI". Unknown values are left
// out, because the plan answers them before the apply resolves them.
func validatePlatformHubFeedPlan(plan schemas.PlatformHubFeedResourceModel, diags *diag.Diagnostics) {
	feedType := plan.FeedType.ValueString()
	if plan.FeedType.IsNull() || plan.FeedType.IsUnknown() {
		return
	}

	if platformHubFeedURITypes[feedType] {
		validatePlatformHubFeedURI(plan, feedType, diags)
	}

	if feedType == "OciRegistry" {
		validatePlatformHubFeedURI(plan, feedType, diags)

		if uri := platformHubFeedKnownString(plan.FeedUri).ValueString(); platformHubFeedNotBlank(uri) &&
			!strings.HasPrefix(strings.ToLower(strings.TrimSpace(uri)), "oci://") {
			diags.AddAttributeError(path.Root("feed_uri"), "Invalid Feed URI",
				"The feed URI of an OCI registry must start with `oci://`, which Octopus answers with \"Feed URI must start with oci://\".")
		}
	}

	switch feedType {
	case "Docker", "AzureContainerRegistry", "GoogleContainerRegistry":
		validatePlatformHubFeedContainerRegistryDownloadPolicy(plan, diags)
	case "NuGet":
		validatePlatformHubFeedNuGetCredentials(plan, diags)
	case "ArtifactoryGeneric":
		if platformHubFeedBlank(plan.Repository) {
			diags.AddAttributeError(path.Root("repository"), "The Repository field is required.",
				"An Artifactory generic feed reads its packages from a repository, which Octopus requires.")
		}
	case "AwsElasticContainerRegistry":
		validatePlatformHubFeedAwsElasticContainerRegistry(plan, diags)
	case "S3":
		validatePlatformHubFeedS3Credentials(plan, diags)
	}
}

// validatePlatformHubFeedAwsElasticContainerRegistry checks the credentials of
// an elastic container registry that does not use the credentials of the worker.
// Octopus stores whatever it is given for them: a registry with an access key
// and no secret key, or with neither, is created and modified without an error,
// and every download it is used for fails, so a configuration that cannot work
// is refused while planning instead.
func validatePlatformHubFeedAwsElasticContainerRegistry(plan schemas.PlatformHubFeedResourceModel, diags *diag.Diagnostics) {
	if platformHubFeedBlank(plan.Region) {
		diags.AddAttributeError(path.Root("region"), "The Region field is required.",
			"An elastic container registry is addressed by the AWS region it resides in, which Octopus requires.")
	}

	if plan.UseMachineCredentials.ValueBool() || plan.AccessKey.IsUnknown() || plan.SecretKey.IsUnknown() {
		return
	}

	if !plan.AccessKey.IsNull() && platformHubFeedNotBlank(plan.AccessKey.ValueString()) {
		secretKeyUsable := !plan.SecretKey.IsNull() && platformHubFeedNotBlank(plan.SecretKey.ValueString())
		if !secretKeyUsable {
			// The diagnostic carries no attribute path, because Terraform would print the line of the configuration, and that line names a secret.
			diags.AddError("The access key has no secret key",
				"secret_key is required when access_key is set, and must not be blank. Octopus stores an access key without a secret key, and every download the registry is used for fails.")
		} else if plan.OidcAuthentication != nil {
			diags.AddWarning("Octopus ignores oidc_authentication",
				"The registry has an access_key, so Octopus authenticates with that and does not store oidc_authentication. Remove one of the two.")
		}

		return
	}

	if plan.OidcAuthentication == nil {
		diags.AddError("The registry has no credentials",
			"Set access_key and secret_key, or oidc_authentication, for an elastic container registry that does not use the credentials of the worker.")
	}
}

// validatePlatformHubFeedURI checks the feed_uri of a feed type that requires
// one. Octopus reads it with Uri.TryCreate(..., UriKind.Absolute), which trims
// the surrounding white space before it reads the value, and answers a value it
// cannot read with "The Feed URL must be a valid URI".
func validatePlatformHubFeedURI(plan schemas.PlatformHubFeedResourceModel, feedType string, diags *diag.Diagnostics) {
	if plan.FeedUri.IsUnknown() {
		// The plan has not resolved the value yet, so it is not the plan's to refuse.
		return
	}

	if plan.FeedUri.IsNull() || strings.TrimSpace(plan.FeedUri.ValueString()) == "" {
		diags.AddAttributeError(path.Root("feed_uri"), "The FeedUri field is required.",
			fmt.Sprintf("A %s feed is addressed by a URI, which Octopus requires.", feedType))
		return
	}

	trimmed := strings.TrimSpace(plan.FeedUri.ValueString())
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host == "" {
		diags.AddAttributeError(path.Root("feed_uri"), "Invalid Feed URI",
			fmt.Sprintf("The feed URI of a %s feed must be an absolute URI naming a scheme, which Octopus answers with \"The Feed URL must be a valid URI\".", feedType))
	}
}

// validatePlatformHubFeedContainerRegistryDownloadPolicy checks the download
// policy of the container registries, whose endpoints take between 1 and 5
// download attempts and a back off between 0 and 3600 seconds.
func validatePlatformHubFeedContainerRegistryDownloadPolicy(plan schemas.PlatformHubFeedResourceModel, diags *diag.Diagnostics) {
	if !plan.DownloadAttempts.IsNull() && !plan.DownloadAttempts.IsUnknown() {
		if attempts := plan.DownloadAttempts.ValueInt64(); attempts < 1 || attempts > 5 {
			diags.AddAttributeError(path.Root("download_attempts"), "Invalid DownloadAttempts",
				"The field DownloadAttempts must be between 1 and 5 for a container registry, which is the range the endpoint takes.")
		}
	}

	if !plan.DownloadRetryBackoffSeconds.IsNull() && !plan.DownloadRetryBackoffSeconds.IsUnknown() {
		if backoff := plan.DownloadRetryBackoffSeconds.ValueInt64(); backoff < 0 || backoff > 3600 {
			diags.AddAttributeError(path.Root("download_retry_backoff_seconds"), "Invalid DownloadRetryBackoffSeconds",
				"The field DownloadRetryBackoffSeconds must be between 0 and 3600 for a container registry, which is the range the endpoint takes.")
		}
	}
}

// validatePlatformHubFeedNuGetCredentials checks the credentials of a NuGet
// feed, which Octopus only reads for a feed addressed over HTTP or HTTPS: a feed
// with a local or SMB address answers with "System configuration does not allow
// Feeds with Local or SMB paths" while that feature is off, and with "Username
// and Password, are only supported for HTTP/HTTPS feeds" while it is on.
func validatePlatformHubFeedNuGetCredentials(plan schemas.PlatformHubFeedResourceModel, diags *diag.Diagnostics) {
	hasCredentials := platformHubFeedNotBlank(plan.Username.ValueString()) || platformHubFeedNotBlank(plan.Password.ValueString())
	if !hasCredentials {
		return
	}

	uri := platformHubFeedKnownString(plan.FeedUri).ValueString()
	if uri == "" {
		return
	}

	scheme := strings.ToLower(uri)
	if !strings.HasPrefix(scheme, "http://") && !strings.HasPrefix(scheme, "https://") {
		diags.AddAttributeError(path.Root("feed_uri"), "Username and Password, are only supported for HTTP/HTTPS feeds",
			"A NuGet feed with a username or a password must be addressed by an HTTP or HTTPS URI, which Octopus answers with \"Username and Password, are only supported for HTTP/HTTPS feeds\".")
	}
}

// validatePlatformHubFeedS3Credentials checks the credentials of an S3 bucket
// feed that does not use the credentials of the worker, which Octopus requires
// as a pair: a write that names neither answers with "AccessKey and SecretKey
// are required". The diagnostic carries no attribute path, because Terraform
// would print the line of the configuration, and one of those lines names a
// secret.
func validatePlatformHubFeedS3Credentials(plan schemas.PlatformHubFeedResourceModel, diags *diag.Diagnostics) {
	if plan.UseMachineCredentials.IsNull() || plan.UseMachineCredentials.IsUnknown() || plan.UseMachineCredentials.ValueBool() {
		return
	}

	for _, credential := range []types.String{plan.AccessKey, plan.SecretKey} {
		if credential.IsUnknown() {
			continue
		}

		if strings.TrimSpace(credential.ValueString()) == "" {
			diags.AddError("AccessKey and SecretKey are required",
				"An S3 bucket feed that does not use the credentials of the worker needs an access_key and a secret_key, which Octopus answers with \"AccessKey and SecretKey are required\".")
			return
		}
	}
}

// platformHubFeedBlank reports a value the configuration definitely leaves out
// or names as an empty string. An unknown value is not blank, because the plan
// has not resolved it yet.
func platformHubFeedBlank(value types.String) bool {
	if value.IsUnknown() {
		return false
	}

	return value.IsNull() || value.ValueString() == ""
}

// platformHubFeedNotBlank reports a value that is neither empty nor white space
// only.
func platformHubFeedNotBlank(value string) bool {
	return strings.TrimSpace(value) != ""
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

	// Octopus answers a download policy only for the feed types that have one, so
	// a feed without one is reported without one rather than with a default that
	// no deployment of the feed uses.
	downloadAttempts := types.Int64Null()
	if feed.DownloadAttempts != nil {
		downloadAttempts = types.Int64Value(int64(schemas.DownloadAttemptsOrDefault(*feed.DownloadAttempts)))
	}

	downloadRetryBackoffSeconds := types.Int64Null()
	if feed.DownloadRetryBackoffSeconds != nil {
		downloadRetryBackoffSeconds = types.Int64Value(int64(*feed.DownloadRetryBackoffSeconds))
	}

	value, diags := types.ObjectValue(schemas.PlatformHubFeedObjectType(), map[string]attr.Value{
		"access_key":                           platformHubFeedPreservedString(feed.AccessKey, types.StringNull()),
		"api_version":                          platformHubFeedPreservedString(feed.ApiVersion, types.StringNull()),
		"download_attempts":                    downloadAttempts,
		"download_retry_backoff_seconds":       downloadRetryBackoffSeconds,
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
	return util.ObjectValue(schemas.PlatformHubFeedOidcAuthenticationObjectType(), map[string]attr.Value{
		"audience":         platformHubFeedKnownString(model.Audience),
		"client_id":        platformHubFeedKnownString(model.ClientId),
		"role_arn":         platformHubFeedKnownString(model.RoleArn),
		"session_duration": platformHubFeedKnownString(model.SessionDuration),
		"subject_keys":     platformHubFeedPreservedList(nil, model.SubjectKeys),
		"tenant_id":        platformHubFeedKnownString(model.TenantId),
	})
}
