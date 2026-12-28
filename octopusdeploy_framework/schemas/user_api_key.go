package schemas

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const UserApiKeyResourceDescription = "user API key"

const (
	UserApiKeyResourceName   = "user_api_key"
	UserApiKeyDataSourceName = "user_api_keys"
)

// UserApiKeyActorTypeUser and UserApiKeyActorTypeAiAgent are the actor types
// the generation endpoint accepts. It resolves an unrecognised name to nothing
// and refuses the request, so these are the only choices the actor_type
// attribute accepts.
const (
	UserApiKeyActorTypeUser    = "User"
	UserApiKeyActorTypeAiAgent = "AiAgent"
)

// userApiKeyExpiresPattern accepts a timestamp in the form the attribute is
// written in and the state is kept in. Octopus answers its timestamps with
// millisecond precision and a numeric offset, which the provider reduces to
// this form; an attribute written any other way would then disagree with the
// state it round trips into, which would replace the key it names.
var userApiKeyExpiresPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`)

// userApiKeyExpiresValidator rejects timestamps that match the shape of an
// expiry but are not dates Octopus can parse, such as 2026-02-30 or an hour
// of 99, which the shape check alone would let through to the apply.
type userApiKeyExpiresValidator struct{}

func (v userApiKeyExpiresValidator) Description(_ context.Context) string {
	return "must be a valid calendar date and time in UTC to whole seconds"
}

func (v userApiKeyExpiresValidator) MarkdownDescription(_ context.Context) string {
	return v.Description(context.Background())
}

func (v userApiKeyExpiresValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if _, err := time.Parse(time.RFC3339, req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid user API key expiry",
			fmt.Sprintf("Attribute expires must be a valid calendar date and time in UTC to whole seconds, such as `2026-06-01T00:00:00Z`, got: %s", req.ConfigValue.ValueString()))
	}
}

type UserApiKeyResourceModel struct {
	UserID          types.String `tfsdk:"user_id"`
	Purpose         types.String `tfsdk:"purpose"`
	Expires         types.String `tfsdk:"expires"`
	ActorType       types.String `tfsdk:"actor_type"`
	APIKey          types.String `tfsdk:"api_key"`
	Hint            types.String `tfsdk:"hint"`
	Created         types.String `tfsdk:"created"`
	LastUsed        types.String `tfsdk:"last_used"`
	IsLastUsedKnown types.Bool   `tfsdk:"is_last_used_timestamp_known"`
	AccessLevel     types.String `tfsdk:"access_level"`

	ResourceModel
}

type UserApiKeysDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	UserID      types.String `tfsdk:"user_id"`
	IDs         types.List   `tfsdk:"ids"`
	Purpose     types.String `tfsdk:"purpose"`
	PartialName types.String `tfsdk:"partial_name"`
	Skip        types.Int64  `tfsdk:"skip"`
	Take        types.Int64  `tfsdk:"take"`

	UserApiKeys types.List `tfsdk:"user_api_keys"`
}

type UserApiKeySchema struct{}

var _ EntitySchema = UserApiKeySchema{}

func (s UserApiKeySchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(UserApiKeyResourceDescription) + " An API key belongs to a user, so this resource generates one for the user it names; keys are system wide, so unlike most Octopus documents they belong to no space. Octopus has no endpoint that changes a key it has issued, so every change to this resource replaces the key with a newly generated one.",
		Attributes: map[string]resourceSchema.Attribute{
			"access_level": resourceSchema.StringAttribute{
				Description: "The access the key grants. The endpoint this resource writes always generates a `FullAccess` key; the narrower levels Octopus offers are not available to it.",
				Computed:    true,
			},
			"actor_type": resourceSchema.StringAttribute{
				Description: "The kind of actor that holds the key, which is `User` or `AiAgent`. Octopus records it with the key and uses it to keep the credentials of agent service accounts apart from those of people: the key of an agent service account has to be `AiAgent`, and Octopus refuses any other type for one. Leaving this out lets Octopus choose, which gives `User` for every user that is not an agent service account.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf(
						UserApiKeyActorTypeUser,
						UserApiKeyActorTypeAiAgent,
					),
				},
			},
			"api_key": resourceSchema.StringAttribute{
				Description: "The generated key. Octopus returns it once, when the key is generated, and never again, so this attribute is kept in the state of this resource rather than read back. Importing a key that already exists cannot recover its value, which is what `hint` identifies it by instead.",
				Computed:    true,
				Sensitive:   true,
			},
			"created": resourceSchema.StringAttribute{
				Description: "The date and time Octopus created the key, in the RFC 3339 form this provider keeps timestamps in.",
				Computed:    true,
			},
			"expires": resourceSchema.StringAttribute{
				Description: "The date and time after which the key can no longer authenticate, written as an RFC 3339 timestamp in UTC to whole seconds, such as `2026-06-01T00:00:00Z`. Leaving this out lets Octopus give the key the default expiry period its authentication settings name. Octopus refuses a date that has already passed, and one that exceeds the maximum expiry period its authentication settings allow; when the credential generating the key expires itself, Octopus refuses a date beyond that as well. Changing this replaces the key, because Octopus does not extend a key it has already issued.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(
						userApiKeyExpiresPattern,
						"must be an RFC 3339 timestamp in UTC to whole seconds, such as `2026-06-01T00:00:00Z`",
					),
					userApiKeyExpiresValidator{},
				},
			},
			"hint": resourceSchema.StringAttribute{
				Description: "The prefix of the key that Octopus reports for a key whose value it no longer has, such as `API-QUMG`, which identifies the key without naming its value.",
				Computed:    true,
			},
			"id": GetIdResourceSchema(),
			"is_last_used_timestamp_known": resourceSchema.BoolAttribute{
				Description: "Whether Octopus keeps track of when the key was last used. A `last_used` of null while this is false means the usage of the key is unknown, which is how a key that predates that tracking is reported, rather than that it has never been used.",
				Computed:    true,
			},
			"last_used": resourceSchema.StringAttribute{
				Description: "The date and time the key last authenticated, in the RFC 3339 form this provider keeps timestamps in, or null when it has never been used or Octopus does not track its usage.",
				Computed:    true,
			},
			"purpose": resourceSchema.StringAttribute{
				Description: "Informational text naming what the key is used for, which is what Octopus lists beside it. Leaving this out stores no text. Changing it replaces the key, because Octopus records it when the key is generated and offers no way to amend it.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"user_id": resourceSchema.StringAttribute{
				Description: "The user the key belongs to. An API key is generated for one user and cannot be moved to another, so changing this replaces the key.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(regexp.MustCompile(`^\S+$`), "must not contain whitespace"),
				},
			},
		},
	}
}

func (s UserApiKeySchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(UserApiKeyResourceDescription + "s. The keys of one user are listed; keys are system wide, so a space does not narrow them. Octopus never reports the value of a key once it has generated it, so the data source answers with the hint it reports instead"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id":   GetIdDatasourceSchema(true),
			"ids":  GetQueryIDsDatasourceSchema(),
			"skip": GetQuerySkipDatasourceSchema(),
			"take": GetQueryTakeDatasourceSchema(),
			"purpose": datasourceSchema.StringAttribute{
				Description: "A filter to search by the whole purpose of a key. Octopus lists only the keys whose purpose contains the value it is given, so the provider matches the whole purpose itself.",
				Optional:    true,
			},
			"partial_name": datasourceSchema.StringAttribute{
				Description: "A filter to search by part of the purpose of a key, which Octopus matches without regard to case. Use `purpose` to match one purpose exactly.",
				Optional:    true,
			},
			"user_id": datasourceSchema.StringAttribute{
				Description: "The user whose keys to list.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"user_api_keys": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about existing user API keys.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"access_level": datasourceSchema.StringAttribute{
							Description: "The access the key grants.",
							Computed:    true,
						},
						"actor_type": datasourceSchema.StringAttribute{
							Description: "The kind of actor that holds the key, which is `User` or `AiAgent`.",
							Computed:    true,
						},
						"created": datasourceSchema.StringAttribute{
							Description: "The date and time Octopus created the key, in the RFC 3339 form this provider keeps timestamps in.",
							Computed:    true,
						},
						"expires": datasourceSchema.StringAttribute{
							Description: "The date and time after which the key can no longer authenticate, in the RFC 3339 form this provider keeps timestamps in, or null when the key does not expire.",
							Computed:    true,
						},
						"hint": datasourceSchema.StringAttribute{
							Description: "The prefix of the key that Octopus reports, such as `API-QUMG`. The value of the key itself is never reported.",
							Computed:    true,
						},
						"id": GetIdDatasourceSchema(true),
						"is_last_used_timestamp_known": datasourceSchema.BoolAttribute{
							Description: "Whether Octopus keeps track of when the key was last used.",
							Computed:    true,
						},
						"last_used": datasourceSchema.StringAttribute{
							Description: "The date and time the key was last used, in the RFC 3339 form this provider keeps timestamps in, or null when it has never been used or Octopus does not track its usage.",
							Computed:    true,
						},
						"purpose": datasourceSchema.StringAttribute{
							Description: "The informational text naming what the key is used for, which is empty when the key was generated without one.",
							Computed:    true,
						},
						"user_id": datasourceSchema.StringAttribute{
							Description: "The user the key belongs to.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

// UserApiKeyObjectType is the attribute type of a single element of the
// user_api_keys list exposed by the data source.
func UserApiKeyObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"access_level":                 types.StringType,
		"actor_type":                   types.StringType,
		"created":                      types.StringType,
		"expires":                      types.StringType,
		"hint":                         types.StringType,
		"id":                           types.StringType,
		"is_last_used_timestamp_known": types.BoolType,
		"last_used":                    types.StringType,
		"purpose":                      types.StringType,
		"user_id":                      types.StringType,
	}
}
