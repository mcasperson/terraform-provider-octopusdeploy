package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type CertificateSchema struct{}

type CertificateModel struct {
	Name                     types.String `tfsdk:"name"`
	Archived                 types.String `tfsdk:"archived"`
	CertificateData          types.String `tfsdk:"certificate_data"`
	CertificateDataFormat    types.String `tfsdk:"certificate_data_format"`
	EnvironmentIDs           types.Set    `tfsdk:"environments"`
	HasPrivateKey            types.Bool   `tfsdk:"has_private_key"`
	IsExpired                types.Bool   `tfsdk:"is_expired"`
	IssuerCommonName         types.String `tfsdk:"issuer_common_name"`
	IssuerDistinguishedName  types.String `tfsdk:"issuer_distinguished_name"`
	IssuerOrganization       types.String `tfsdk:"issuer_organization"`
	NotAfter                 types.String `tfsdk:"not_after"`
	NotBefore                types.String `tfsdk:"not_before"`
	Notes                    types.String `tfsdk:"notes"`
	Password                 types.String `tfsdk:"password"`
	ReplacedBy               types.String `tfsdk:"replaced_by"`
	SelfSigned               types.Bool   `tfsdk:"self_signed"`
	SerialNumber             types.String `tfsdk:"serial_number"`
	SignatureAlgorithmName   types.String `tfsdk:"signature_algorithm_name"`
	SpaceID                  types.String `tfsdk:"space_id"`
	SubjectAlternativeNames  types.List   `tfsdk:"subject_alternative_names"`
	SubjectCommonName        types.String `tfsdk:"subject_common_name"`
	SubjectDistinguishedName types.String `tfsdk:"subject_distinguished_name"`
	SubjectOrganization      types.String `tfsdk:"subject_organization"`
	TenantedDeploymentMode   types.String `tfsdk:"tenanted_deployment_participation"`
	TenantIDs                types.Set    `tfsdk:"tenants"`
	TenantTags               types.List   `tfsdk:"tenant_tags"`
	Thumbprint               types.String `tfsdk:"thumbprint"`
	Version                  types.Int64  `tfsdk:"version"`

	ResourceModel
}

func (c CertificateSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages certificates in Octopus Deploy. Octopus parses the certificate it is given and derives everything else from it, so the identity attributes (`certificate_data_format`, " +
			"`has_private_key`, `is_expired`, `issuer_*`, `not_after`, `not_before`, `self_signed`, `serial_number`, `signature_algorithm_name`, `subject_*`, `subject_alternative_names`, `thumbprint` and `version`) are read " +
			"only: naming one with a value Octopus does not report for the certificate ends the apply with `Provider produced inconsistent result after apply`.",
		Attributes: map[string]resourceSchema.Attribute{
			"archived": resourceSchema.StringAttribute{
				Description: "The date Octopus archived this certificate, in Octopus's own layout (`2006-01-02T15:04:05.000-07:00`), empty while it is live. Nothing in this resource archives a certificate and Octopus ignores an archived value that is sent to it. A certificate whose data has been replaced by this resource comes back archived after `terraform destroy`, because Octopus then restores the certificate that was displaced (see `replaced_by`).",
				Computed:    true,
				Optional:    true,
			},
			"certificate_data": resourceSchema.StringAttribute{
				Description: "The certificate itself, either as PEM text - a `CERTIFICATE` block, plus a `PRIVATE KEY` block when the private key is wanted - or as the base64 of a DER or PKCS#12 file. Octopus reads the certificate out of it and refuses anything it cannot parse (`Certificate data is required.`, `Unable to parse certificate. Please check the certificate data and try again.`) as well as any certificate whose subject common name is longer than 64 characters (`Common Name must not exceed 64 characters (RFC 5280). The provided value has 70 characters.`). Octopus never returns the content, so an import reads none of it and the first apply afterwards writes it back. Changing it sends the value to Octopus's replace endpoint, which archives the certificate that was there.",
				Required:    true,
				Sensitive:   true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"certificate_data_format": getCertificateDataFormatResourceSchema(),
			"environments":            getEnvironmentsResourceSchema("A set of environment IDs associated with this resource. Octopus rejects an environment it cannot see in the certificate's space with `The following resources were not found: Environments-…`, and answers the list in an order of its own, so the order they are written in here is not significant."),
			"has_private_key": resourceSchema.BoolAttribute{
				Description: "Indicates if the certificate has a private key. Octopus reads this from the certificate data: true for a PKCS#12 archive holding a key, or a PEM bundle with a `PRIVATE KEY` block; false for a bare certificate.",
				Computed:    true,
				Optional:    true,
			},
			"id": GetIdResourceSchema(),
			"is_expired": resourceSchema.BoolAttribute{
				Description: "Indicates if the certificate has expired, taken from `not_after`. Octopus accepts an expired certificate and reports it as one.",
				Computed:    true,
				Optional:    true,
			},
			"issuer_common_name": resourceSchema.StringAttribute{
				Description: "The common name of the certificate's issuer. This is the subject common name whenever `self_signed` is true.",
				Computed:    true,
				Optional:    true,
			},
			"issuer_distinguished_name": resourceSchema.StringAttribute{
				Description: "The issuer's distinguished name as Octopus renders it, for example `CN=example service,O=Acme Ltd`.",
				Computed:    true,
				Optional:    true,
			},
			"issuer_organization": resourceSchema.StringAttribute{
				Description: "The first organization in the issuer's distinguished name; only the first is reported.",
				Computed:    true,
				Optional:    true,
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name of this certificate: between 1 and 200 characters, and not the word `all`. Octopus does not require names to be unique, so two certificates may share one, and it stores the name without trimming it. A name longer than 200 characters is not refused with a message a client can act on - it fails inside Octopus with `String or binary data would be truncated in table 'Octopus.Space.Certificate', column 'Name'`.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"not_after": resourceSchema.StringAttribute{
				Description: "The end of the certificate's validity period as Octopus read it from the certificate, in Octopus's own layout (`2006-01-02T15:04:05.000-07:00`).",
				Computed:    true,
				Optional:    true,
			},
			"not_before": resourceSchema.StringAttribute{
				Description: "The start of the certificate's validity period as Octopus read it from the certificate, in Octopus's own layout (`2006-01-02T15:04:05.000-07:00`).",
				Computed:    true,
				Optional:    true,
			},
			"notes": resourceSchema.StringAttribute{
				Description: "Notes attached to the certificate, at most 10240 characters (`The field Notes must be a string or array type with a maximum length of '10240'.`).",
				Computed:    true,
				Optional:    true,
			},
			"password": resourceSchema.StringAttribute{
				Description: "The password protecting `certificate_data` when it is a password-protected PKCS#12 archive; leave it out when the certificate needs none. Octopus never returns it, so an import cannot read it. A password that does not open the archive is refused (`Incorrect password (otherwise possible corrupt file)`), as is an encrypted archive whose password is not given (`Missing password (otherwise possible corrupt file)`). It cannot be changed on its own, because Octopus opens the certificate that is currently stored with the new password, so change it in the same apply as a `certificate_data` archive already encrypted to the new password; dropping it from the configuration of an encrypted archive is refused the same way.",
				Optional:    true,
				Sensitive:   true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"replaced_by": resourceSchema.StringAttribute{
				Description: "Read only, and empty for the certificate this resource manages. When `certificate_data` is replaced, Octopus keeps the certificate it displaced as a second document whose id is `<id>-r-xxxxx` and whose `replaced_by` names the one held here; that document is hidden from Octopus's default certificate listing, and destroying this resource restores it under this id instead of deleting it.",
				Computed:    true,
				Optional:    true,
			},
			"self_signed": resourceSchema.BoolAttribute{
				Description: "Indicates if the certificate is self-signed, taken from the certificate: true when its issuer is itself.",
				Computed:    true,
				Optional:    true,
			},
			"serial_number": resourceSchema.StringAttribute{
				Description: "The certificate's serial number as Octopus renders it, in upper-case hexadecimal.",
				Computed:    true,
				Optional:    true,
			},
			"signature_algorithm_name": resourceSchema.StringAttribute{
				Description: "The algorithm the certificate is signed with as Octopus names it, for example `SHA-256withRSA` or `SHA-256withECDSA`.",
				Computed:    true,
				Optional:    true,
			},
			"subject_alternative_names": resourceSchema.ListAttribute{
				Description: "The certificate's subject alternative names as Octopus renders them, in the order the certificate lists them: `DNS Name=beta.example.com`, `IP=10.0.0.1`. A value sent here is ignored.",
				Computed:    true,
				Optional:    true,
				ElementType: types.StringType,
			},
			"subject_common_name": resourceSchema.StringAttribute{
				Description: "The certificate's common name. Octopus refuses a certificate whose common name is longer than 64 characters.",
				Computed:    true,
				Optional:    true,
			},
			"subject_distinguished_name": resourceSchema.StringAttribute{
				Description: "The certificate's subject as Octopus renders it, for example `CN=example service,O=Acme Ltd`.",
				Computed:    true,
				Optional:    true,
			},
			"subject_organization": resourceSchema.StringAttribute{
				Description: "The first organization in the certificate's subject; only the first is reported.",
				Computed:    true,
				Optional:    true,
			},
			"tenanted_deployment_participation": resourceSchema.StringAttribute{
				Description: "The tenanted deployment mode of the resource. Valid account types are `Untenanted`, `TenantedOrUntenanted`, or `Tenanted`. A certificate that names tenants or tenant tags cannot be `Untenanted`: on create Octopus raises the mode to `Tenanted` with no message, so such a configuration ends the apply with `… .tenanted_deployment_participation: was cty.StringVal(\"Untenanted\"), but now cty.StringVal(\"Tenanted\")`, while a modify asking for `Untenanted` on a certificate that already holds a wider mode is answered with that wider mode, so neither reaches an empty plan. `Tenanted` with neither tenants nor tenant tags is refused (`You must associate this item with tenants to use Tenanted deployment mode. You can associate it with certain tenants directly, or use tenant tags to associate it indirectly with any matching tenants.`).",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(
						"Untenanted",
						"TenantedOrUntenanted",
						"Tenanted",
					),
				},
			},
			"tenants": util.ResourceSet(types.StringType).
				Description("The IDs of the tenants this certificate is available to. Octopus rejects a tenant it cannot see in the certificate's space with `The following resources were not found: Tenants-…`, and keeps these in a set, answering them in an order of its own, so the order they are written in here is not significant.").
				Optional().
				Computed().
				Build(),
			"tenant_tags": resourceSchema.ListAttribute{
				Description: "A list of tenant tags associated with this certificate, each a canonical tag name (`TagSetName/TagName`). Octopus refuses anything else with `'…' is not a valid tag. Tags must be in the form 'TagSetName/TagName' (for example 'Region/APAC').` and any tag the space does not hold with `Unable to find matching tag from canonical tag name …`. These come back in the order they were written.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"thumbprint": resourceSchema.StringAttribute{
				Description: "The certificate's thumbprint, which is how Octopus identifies it. Two certificates carrying the same certificate share a thumbprint: Octopus does not stop that.",
				Computed:    true,
				Optional:    true,
			},
			"version": resourceSchema.Int64Attribute{
				Description: "The X.509 version of the certificate as Octopus read it - normally 3 - not a revision counter for the record.",
				Computed:    true,
				Optional:    true,
			},
			"space_id": resourceSchema.StringAttribute{
				Description: "The ID of the space holding the certificate. The certificate is created there even when it is not the space the provider is configured with.",
				Optional:    true,
				Computed:    true,
			},
		},
	}
}
