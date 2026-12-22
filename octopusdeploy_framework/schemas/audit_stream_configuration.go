package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const AuditStreamConfigurationResourceDescription = "audit stream configuration"

const (
	AuditStreamConfigurationResourceName   = "audit_stream_configuration"
	AuditStreamConfigurationDataSourceName = "audit_stream_configuration"
)

// Octopus keeps one audit stream configuration per instance and addresses it by
// its route rather than by an ID it allocates, so this resource gives that
// document the same ID in every state it holds.
const AuditStreamConfigurationID = "audit-stream"

// The protocols the OpenTelemetry sink of an audit stream speaks. Octopus
// deserialises this property into an enum that holds these two names and refuses
// any other, and reads an absent one as HttpProtobuf.
const (
	AuditStreamOpenTelemetryProtocolHttpProtobuf = "HttpProtobuf"
	AuditStreamOpenTelemetryProtocolGrpc         = "Grpc"
)

// The token Octopus replaces with the secret of an OpenTelemetry audit stream
// when it builds the endpoint URL and the header values it connects with. A
// secret that no value uses is refused, as is a token that no secret backs.
const AuditStreamOpenTelemetrySecretToken = "#{Secret}"

type AuditStreamConfigurationResourceModel struct {
	Active        types.Bool                        `tfsdk:"active"`
	Description   types.String                      `tfsdk:"description"`
	OpenTelemetry *OpenTelemetryStreamResourceModel `tfsdk:"open_telemetry"`
	Splunk        *SplunkStreamResourceModel        `tfsdk:"splunk"`
	SumoLogic     *SumoLogicStreamResourceModel     `tfsdk:"sumo_logic"`

	ResourceModel
}

type SplunkStreamResourceModel struct {
	Endpoint            types.String `tfsdk:"endpoint"`
	EventCollectorToken types.String `tfsdk:"event_collector_token"`
}

type SumoLogicStreamResourceModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
}

type OpenTelemetryStreamResourceModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
	Protocol types.String `tfsdk:"protocol"`
	Headers  types.Map    `tfsdk:"headers"`
	Secret   types.String `tfsdk:"secret"`
}

type AuditStreamConfigurationDataSourceModel struct {
	Active        types.Bool                          `tfsdk:"active"`
	Description   types.String                        `tfsdk:"description"`
	OpenTelemetry *OpenTelemetryStreamDataSourceModel `tfsdk:"open_telemetry"`
	Splunk        *SplunkStreamDataSourceModel        `tfsdk:"splunk"`
	SumoLogic     *SumoLogicStreamDataSourceModel     `tfsdk:"sumo_logic"`

	ID types.String `tfsdk:"id"`
}

type SplunkStreamDataSourceModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
}

type SumoLogicStreamDataSourceModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
}

type OpenTelemetryStreamDataSourceModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
	Protocol types.String `tfsdk:"protocol"`
	Headers  types.Map    `tfsdk:"headers"`
}

type AuditStreamConfigurationSchema struct{}

var _ EntitySchemaWithResourceValidators = AuditStreamConfigurationSchema{}

func (s AuditStreamConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(AuditStreamConfigurationResourceDescription) + " There is one audit stream configuration per Octopus Deploy instance, it is system wide, so it belongs to no space, and Octopus applies it to every space at once. Octopus replaces the whole configuration with each change, so an attribute left out of this resource is cleared in Octopus as well, and it holds the configuration whether or not a destination is set for it. Naming a destination this resource does not currently hold replaces that destination outright, credential included.",
		Attributes: map[string]resourceSchema.Attribute{
			"active": resourceSchema.BoolAttribute{
				Description: "Whether Octopus streams its audit events to the configured destination. Leaving it out has Octopus stream nothing, which keeps the destination configured without sending anything to it.",
				Optional:    true,
				Computed:    true,
			},
			"description": resourceSchema.StringAttribute{
				Description: "A note Octopus shows beside the configuration, which is empty when it is left out.",
				Optional:    true,
			},
			"id": GetIdResourceSchema(),
			"open_telemetry": resourceSchema.SingleNestedAttribute{
				Description: "The OpenTelemetry collector Octopus streams its audit events to. Exactly one of `open_telemetry`, `splunk` and `sumo_logic` is configured; Octopus holds one destination, so naming a second replaces the first.",
				Optional:    true,
				Attributes: map[string]resourceSchema.Attribute{
					"endpoint": resourceSchema.StringAttribute{
						Description: "The HTTP or HTTPS URL of the collector endpoint Octopus sends audit events to, which Octopus refuses as any other kind of URL with `The provided OpenTelemetry endpoint URL is not a valid HTTP(S) URL.` It may name `" + AuditStreamOpenTelemetrySecretToken + "`, which Octopus replaces with the value of `secret` when it connects.",
						Required:    true,
					},
					"headers": resourceSchema.MapAttribute{
						Description: "The headers Octopus sends with each request to the collector, which are none when this is left out - Octopus holds an empty set as no headers at all. Their values may name `" + AuditStreamOpenTelemetrySecretToken + "`, which Octopus replaces with `secret` when it connects. An empty set cannot be asked for here, because Octopus answers one as no headers and the configuration would then never match.",
						ElementType: types.StringType,
						Optional:    true,
						Validators: []validator.Map{
							mapvalidator.SizeAtLeast(1),
						},
					},
					"protocol": resourceSchema.StringAttribute{
						Description: "The protocol the collector speaks, which is `HttpProtobuf` or `Grpc`. Octopus reads one that is left out as `HttpProtobuf` and refuses any other name with `Requested value '<name>' was not found.`",
						Optional:    true,
						Computed:    true,
						Validators: []validator.String{
							stringvalidator.OneOf(
								AuditStreamOpenTelemetryProtocolHttpProtobuf,
								AuditStreamOpenTelemetryProtocolGrpc,
							),
						},
					},
					"secret": resourceSchema.StringAttribute{
						Description: "The credential Octopus substitutes for `" + AuditStreamOpenTelemetrySecretToken + "` in `endpoint` and in the values of `headers`. Octopus never returns it, so it is kept in the state of this resource and re-applied whenever the configuration is written. Octopus refuses both halves of the pairing: a secret that no endpoint or header names, with `A secret has been provided but it is not used in the endpoint URL or the header values`, and a destination naming the token while the write carries no secret, with `No secret has been provided but the endpoint URL or the header values have the secret substitution token`. The credential can therefore only be dropped together with the token it stands for.",
						Optional:    true,
						Sensitive:   true,
					},
				},
			},
			"splunk": resourceSchema.SingleNestedAttribute{
				Description: "The Splunk HTTP Event Collector Octopus streams its audit events to. Exactly one of `open_telemetry`, `splunk` and `sumo_logic` is configured; Octopus holds one destination, so naming a second replaces the first.",
				Optional:    true,
				Attributes: map[string]resourceSchema.Attribute{
					"endpoint": resourceSchema.StringAttribute{
						Description: "The HTTP or HTTPS URL of the HTTP Event Collector Octopus sends audit events to, which Octopus refuses as any other kind of URL with `The provided Splunk endpoint URL is not a valid HTTP(S) URL.`",
						Required:    true,
					},
					"event_collector_token": resourceSchema.StringAttribute{
						Description: "The token of the HTTP Event Collector, which Octopus never returns - it reports a token as stored whether or not the destination has one - so this resource holds the only copy of it and re-applies it whenever the configuration is written. A destination can be created without one, which Octopus accepts and stores as no token at all. Octopus keeps the token it holds whenever a write names no new one and offers no way to drop it, so leaving this out of an existing configuration leaves that token in place; naming another destination, or removing this resource, is what removes it.",
						Optional:    true,
						Sensitive:   true,
					},
				},
			},
			"sumo_logic": resourceSchema.SingleNestedAttribute{
				Description: "The Sumo Logic HTTP source Octopus streams its audit events to. Exactly one of `open_telemetry`, `splunk` and `sumo_logic` is configured; Octopus holds one destination, so naming a second replaces the first.",
				Optional:    true,
				Attributes: map[string]resourceSchema.Attribute{
					"endpoint": resourceSchema.StringAttribute{
						Description: "The HTTP or HTTPS URL of the Sumo Logic hosted collector Octopus sends audit events to. Octopus keeps it as a secret and never returns it, and refuses a value it cannot read as an HTTP or HTTPS URL with `The provided Sumo Logic endpoint URL is not a valid HTTP(S) URL.` It has to be named whenever the block is, because Octopus has no destination to take the URL from until this one exists.",
						Required:    true,
						Sensitive:   true,
					},
				},
			},
		},
	}
}

// Octopus reads a configuration naming no destination as one that has none, and
// a destination it cannot recognise as a failure, so a resource has to name one
// of the three it holds.
func (s AuditStreamConfigurationSchema) GetResourceConfigValidators() []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(
			path.MatchRoot("open_telemetry"),
			path.MatchRoot("splunk"),
			path.MatchRoot("sumo_logic"),
		),
	}
}

func (s AuditStreamConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(AuditStreamConfigurationResourceDescription + "s. There is one audit stream configuration per Octopus Deploy instance, it is system wide, so it belongs to no space, and it is reported without the credentials it holds, which Octopus never returns."),
		Attributes: map[string]datasourceSchema.Attribute{
			"active": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus streams its audit events to the configured destination.",
				Computed:    true,
			},
			"description": datasourceSchema.StringAttribute{
				Description: "The note Octopus shows beside the configuration, or null when it names none.",
				Computed:    true,
			},
			"id": GetIdDatasourceSchema(true),
			"open_telemetry": datasourceSchema.SingleNestedAttribute{
				Description: "The OpenTelemetry collector the configuration streams to, or null when the configuration names another destination or none at all.",
				Computed:    true,
				Attributes: map[string]datasourceSchema.Attribute{
					"endpoint": datasourceSchema.StringAttribute{
						Description: "The HTTP or HTTPS URL of the collector endpoint, as Octopus holds it, which is the unexpanded form of any URL naming the secret token.",
						Computed:    true,
					},
					"headers": datasourceSchema.MapAttribute{
						Description: "The headers Octopus sends with each request to the collector, as Octopus holds them, which are the unexpanded form of any value naming the secret token. Octopus reports no header as none at all.",
						Computed:    true,
						ElementType: types.StringType,
					},
					"protocol": datasourceSchema.StringAttribute{
						Description: "The protocol the collector speaks, which is `HttpProtobuf` or `Grpc`.",
						Computed:    true,
					},
				},
			},
			"splunk": datasourceSchema.SingleNestedAttribute{
				Description: "The Splunk HTTP Event Collector the configuration streams to, or null when the configuration names another destination or none at all. Its token is never reported.",
				Computed:    true,
				Attributes: map[string]datasourceSchema.Attribute{
					"endpoint": datasourceSchema.StringAttribute{
						Description: "The HTTP or HTTPS URL of the HTTP Event Collector.",
						Computed:    true,
					},
				},
			},
			"sumo_logic": datasourceSchema.SingleNestedAttribute{
				Description: "The Sumo Logic HTTP source the configuration streams to, or null when the configuration names another destination or none at all. The URL of a Sumo Logic source is a credential, so Octopus never reports it, which leaves this block without anything to report beyond its own presence.",
				Computed:    true,
				Attributes: map[string]datasourceSchema.Attribute{
					"endpoint": datasourceSchema.StringAttribute{
						Description: "Always null: Octopus holds the URL of a Sumo Logic source as a secret and never returns it, so the presence of this block is the only report a Sumo Logic destination gets.",
						Computed:    true,
						Sensitive:   true,
					},
				},
			},
		},
	}
}
