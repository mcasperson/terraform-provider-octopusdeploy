package schemas

import (
	"strconv"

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

const PlatformHubCertificateResourceDescription = "Platform Hub certificate"

const (
	PlatformHubCertificateResourceName   = "platform_hub_certificate"
	PlatformHubCertificateDataSourceName = "platform_hub_certificates"
)

// PlatformHubCertificateNotesMaxLength is the limit the create endpoint applies
// to the Notes property, which it reports as "The field Notes must be less than
// or equal to 10240 characters." when it is exceeded.
const PlatformHubCertificateNotesMaxLength = 10240

type PlatformHubCertificateResourceModel struct {
	Name                     types.String `tfsdk:"name"`
	Slug                     types.String `tfsdk:"slug"`
	Notes                    types.String `tfsdk:"notes"`
	CertificateData          types.String `tfsdk:"certificate_data"`
	Password                 types.String `tfsdk:"password"`
	Archived                 types.String `tfsdk:"archived"`
	CertificateDataFormat    types.String `tfsdk:"certificate_data_format"`
	HasPrivateKey            types.Bool   `tfsdk:"has_private_key"`
	IsExpired                types.Bool   `tfsdk:"is_expired"`
	IssuerCommonName         types.String `tfsdk:"issuer_common_name"`
	IssuerDistinguishedName  types.String `tfsdk:"issuer_distinguished_name"`
	IssuerOrganization       types.String `tfsdk:"issuer_organization"`
	NotAfter                 types.String `tfsdk:"not_after"`
	NotBefore                types.String `tfsdk:"not_before"`
	SelfSigned               types.Bool   `tfsdk:"self_signed"`
	SerialNumber             types.String `tfsdk:"serial_number"`
	SignatureAlgorithmName   types.String `tfsdk:"signature_algorithm_name"`
	SubjectAlternativeNames  types.List   `tfsdk:"subject_alternative_names"`
	SubjectCommonName        types.String `tfsdk:"subject_common_name"`
	SubjectDistinguishedName types.String `tfsdk:"subject_distinguished_name"`
	SubjectOrganization      types.String `tfsdk:"subject_organization"`
	Thumbprint               types.String `tfsdk:"thumbprint"`
	Version                  types.Int64  `tfsdk:"version"`

	ResourceModel
}

type PlatformHubCertificatesDataSourceModel struct {
	ID                      types.String `tfsdk:"id"`
	IDs                     types.List   `tfsdk:"ids"`
	Archived                types.Bool   `tfsdk:"archived"`
	Name                    types.String `tfsdk:"name"`
	PartialName             types.String `tfsdk:"partial_name"`
	Skip                    types.Int64  `tfsdk:"skip"`
	Take                    types.Int64  `tfsdk:"take"`
	PlatformHubCertificates types.List   `tfsdk:"platform_hub_certificates"`
}

type PlatformHubCertificateSchema struct{}

var _ EntitySchema = PlatformHubCertificateSchema{}

func (s PlatformHubCertificateSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(PlatformHubCertificateResourceDescription) + " A Platform Hub certificate is system wide, so it belongs to no space.",
		Attributes: map[string]resourceSchema.Attribute{
			"archived": resourceSchema.StringAttribute{
				Description: "The date and time this " + PlatformHubCertificateResourceDescription + " was archived, in the format Octopus reports it in, or null while it is not archived. Destroying this resource archives the certificate before deleting it because Octopus refuses to delete a certificate that is not archived.",
				Computed:    true,
			},
			"certificate_data": resourceSchema.StringAttribute{
				Description: "The certificate itself, which is either the base64 encoded bytes of a PKCS#12 or DER certificate or the PEM text of one. Octopus reads everything else about the certificate from it and reports the format it recognised in certificate_data_format. Octopus never returns this value, so it stays in state; changing it replaces the certificate because Octopus replaces certificate material by creating another certificate rather than editing this one.",
				Required:    true,
				Sensitive:   true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"certificate_data_format": resourceSchema.StringAttribute{
				Description: "The format Octopus recognised in certificate_data, which is `Pem`, `Pkcs12` or `Der`.",
				Computed:    true,
			},
			"has_private_key": resourceSchema.BoolAttribute{
				Description: "Indicates if the certificate supplied in certificate_data carries its private key.",
				Computed:    true,
			},
			"id": GetIdResourceSchema(),
			"is_expired": resourceSchema.BoolAttribute{
				Description: "Indicates if the certificate has expired, which Octopus works out from not_after.",
				Computed:    true,
			},
			"issuer_common_name": resourceSchema.StringAttribute{
				Description: "The common name of the issuer of this " + PlatformHubCertificateResourceDescription + ", which Octopus reads from the certificate.",
				Computed:    true,
			},
			"issuer_distinguished_name": resourceSchema.StringAttribute{
				Description: "The distinguished name of the issuer of this " + PlatformHubCertificateResourceDescription + ", which Octopus reads from the certificate.",
				Computed:    true,
			},
			"issuer_organization": resourceSchema.StringAttribute{
				Description: "The organization of the issuer of this " + PlatformHubCertificateResourceDescription + ", which Octopus reads from the certificate.",
				Computed:    true,
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name of this " + PlatformHubCertificateResourceDescription + ". It can have at most 200 characters, and must not be `all`. It does not have to be unique, and Octopus keeps surrounding white space.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					platformHubCertificateNameValidator{},
				},
			},
			"not_after": resourceSchema.StringAttribute{
				Description: "The last date and time the certificate is valid for, in the format Octopus reports it in.",
				Computed:    true,
			},
			"not_before": resourceSchema.StringAttribute{
				Description: "The first date and time the certificate is valid for, in the format Octopus reports it in.",
				Computed:    true,
			},
			"notes": resourceSchema.StringAttribute{
				Description: "The description of this " + PlatformHubCertificateResourceDescription + ", which is limited to " + strconv.Itoa(PlatformHubCertificateNotesMaxLength) + " characters. Leaving it out clears the notes of a certificate that has them.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(PlatformHubCertificateNotesMaxLength),
				},
			},
			"password": resourceSchema.StringAttribute{
				Description: "The password protecting the private key of the certificate supplied in certificate_data, which is needed when the PKCS#12 is encrypted. Octopus never returns it, so it stays in state; changing it replaces the certificate because the certificate is what carries the key.",
				Optional:    true,
				Sensitive:   true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"self_signed": resourceSchema.BoolAttribute{
				Description: "Indicates if the certificate was signed by its own subject, which Octopus works out from the certificate.",
				Computed:    true,
			},
			"serial_number": resourceSchema.StringAttribute{
				Description: "The serial number of this " + PlatformHubCertificateResourceDescription + ", which Octopus reads from the certificate.",
				Computed:    true,
			},
			"signature_algorithm_name": resourceSchema.StringAttribute{
				Description: "The algorithm the certificate was signed with, which Octopus reads from the certificate.",
				Computed:    true,
			},
			"slug": resourceSchema.StringAttribute{
				Description: "The slug Octopus addresses this " + PlatformHubCertificateResourceDescription + " by. Leave it out to let Octopus derive it from the name, and Octopus appends a number to it when another certificate already uses the derived value. Slugs are unique across the instance, which no plan can check: Octopus refuses a duplicate with \"A platform hub certificate with this slug already exists. Please choose a different slug.\".",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
				Validators: []validator.String{
					platformHubCertificateSlugValidator{},
				},
			},
			"subject_alternative_names": resourceSchema.ListAttribute{
				Description: "The subject alternative names of this " + PlatformHubCertificateResourceDescription + ", which Octopus reads from the certificate. A certificate without any has an empty list.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"subject_common_name": resourceSchema.StringAttribute{
				Description: "The common name of the subject of this " + PlatformHubCertificateResourceDescription + ", which Octopus reads from the certificate. Octopus refuses a common name longer than 64 characters.",
				Computed:    true,
			},
			"subject_distinguished_name": resourceSchema.StringAttribute{
				Description: "The distinguished name of the subject of this " + PlatformHubCertificateResourceDescription + ", which Octopus reads from the certificate.",
				Computed:    true,
			},
			"subject_organization": resourceSchema.StringAttribute{
				Description: "The organization of the subject of this " + PlatformHubCertificateResourceDescription + ", which Octopus reads from the certificate.",
				Computed:    true,
			},
			"thumbprint": resourceSchema.StringAttribute{
				Description: "The thumbprint of this " + PlatformHubCertificateResourceDescription + ", which Octopus reads from the certificate and uses to address it.",
				Computed:    true,
			},
			"version": resourceSchema.Int64Attribute{
				Description: "The X.509 version of this " + PlatformHubCertificateResourceDescription + ", which Octopus reads from the certificate.",
				Computed:    true,
			},
		},
	}
}

func (s PlatformHubCertificateSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(PlatformHubCertificateResourceDescription + "s. A Platform Hub certificate is system wide, so a space does not narrow them."),
		Attributes: map[string]datasourceSchema.Attribute{
			"archived": datasourceSchema.BoolAttribute{
				Description: "A filter to search for archived certificates when it is true and for certificates that are not archived when it is false. Leaving it out answers with the certificates that are not archived, which is all Octopus reports by default.",
				Optional:    true,
			},
			"id":  GetIdDatasourceSchema(true),
			"ids": GetQueryIDsDatasourceSchema(),
			"name": datasourceSchema.StringAttribute{
				Description: "A filter to search by the whole name of a certificate. The provider applies this itself because Octopus matches the name it is given as part of a name, a subject or a thumbprint.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"partial_name": datasourceSchema.StringAttribute{
				Description: "A filter to search by part of a name, which the provider matches without regard to case. Octopus's own search also matches the subject and the thumbprint of a certificate, but this data source narrows the results by name alone. Use `name` to match one certificate exactly.",
				Optional:    true,
			},
			"platform_hub_certificates": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about existing Platform Hub certificates.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"archived": datasourceSchema.StringAttribute{
							Description: "The date and time the certificate was archived, or null while it is not archived.",
							Computed:    true,
						},
						"certificate_data_format": datasourceSchema.StringAttribute{
							Description: "The format of the certificate, which is `Pem`, `Pkcs12` or `Der`.",
							Computed:    true,
						},
						"has_private_key": datasourceSchema.BoolAttribute{
							Description: "Indicates if the certificate carries its private key.",
							Computed:    true,
						},
						"id": GetIdDatasourceSchema(true),
						"is_expired": datasourceSchema.BoolAttribute{
							Description: "Indicates if the certificate has expired.",
							Computed:    true,
						},
						"issuer_common_name": datasourceSchema.StringAttribute{
							Description: "The common name of the issuer of the certificate.",
							Computed:    true,
						},
						"issuer_distinguished_name": datasourceSchema.StringAttribute{
							Description: "The distinguished name of the issuer of the certificate.",
							Computed:    true,
						},
						"issuer_organization": datasourceSchema.StringAttribute{
							Description: "The organization of the issuer of the certificate.",
							Computed:    true,
						},
						"name": datasourceSchema.StringAttribute{
							Description: "The name of the certificate.",
							Computed:    true,
						},
						"not_after": datasourceSchema.StringAttribute{
							Description: "The last date and time the certificate is valid for.",
							Computed:    true,
						},
						"not_before": datasourceSchema.StringAttribute{
							Description: "The first date and time the certificate is valid for.",
							Computed:    true,
						},
						"notes": datasourceSchema.StringAttribute{
							Description: "The description of the certificate.",
							Computed:    true,
						},
						"self_signed": datasourceSchema.BoolAttribute{
							Description: "Indicates if the certificate was signed by its own subject.",
							Computed:    true,
						},
						"serial_number": datasourceSchema.StringAttribute{
							Description: "The serial number of the certificate.",
							Computed:    true,
						},
						"signature_algorithm_name": datasourceSchema.StringAttribute{
							Description: "The algorithm the certificate was signed with.",
							Computed:    true,
						},
						"slug": datasourceSchema.StringAttribute{
							Description: "The slug Octopus addresses the certificate by.",
							Computed:    true,
						},
						"subject_alternative_names": datasourceSchema.ListAttribute{
							Description: "The subject alternative names of the certificate.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"subject_common_name": datasourceSchema.StringAttribute{
							Description: "The common name of the subject of the certificate.",
							Computed:    true,
						},
						"subject_distinguished_name": datasourceSchema.StringAttribute{
							Description: "The distinguished name of the subject of the certificate.",
							Computed:    true,
						},
						"subject_organization": datasourceSchema.StringAttribute{
							Description: "The organization of the subject of the certificate.",
							Computed:    true,
						},
						"thumbprint": datasourceSchema.StringAttribute{
							Description: "The thumbprint of the certificate.",
							Computed:    true,
						},
						"version": datasourceSchema.Int64Attribute{
							Description: "The X.509 version of the certificate.",
							Computed:    true,
						},
					},
				},
			},
			"skip": GetQuerySkipDatasourceSchema(),
			"take": GetQueryTakeDatasourceSchema(),
		},
	}
}

// PlatformHubCertificateObjectType is the attribute type of a single element of
// the platform_hub_certificates list exposed by the data source. The
// certificate and its password are left out because Octopus never reports them.
func PlatformHubCertificateObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"archived":                   types.StringType,
		"certificate_data_format":    types.StringType,
		"has_private_key":            types.BoolType,
		"id":                         types.StringType,
		"is_expired":                 types.BoolType,
		"issuer_common_name":         types.StringType,
		"issuer_distinguished_name":  types.StringType,
		"issuer_organization":        types.StringType,
		"name":                       types.StringType,
		"not_after":                  types.StringType,
		"not_before":                 types.StringType,
		"notes":                      types.StringType,
		"self_signed":                types.BoolType,
		"serial_number":              types.StringType,
		"signature_algorithm_name":   types.StringType,
		"slug":                       types.StringType,
		"subject_alternative_names":  types.ListType{ElemType: types.StringType},
		"subject_common_name":        types.StringType,
		"subject_distinguished_name": types.StringType,
		"subject_organization":       types.StringType,
		"thumbprint":                 types.StringType,
		"version":                    types.Int64Type,
	}
}
