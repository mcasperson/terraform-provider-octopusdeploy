package schemas

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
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

var (
	certificateNotBlank = regexp.MustCompile(`\S`)
	certificateSpaceID  = regexp.MustCompile(`^(?i:spaces)-\d+$`)
)

func (c CertificateSchema) GetResourceSchema() resourceSchema.Schema {
	members := func(description string) resourceSchema.SetAttribute {
		return resourceSchema.SetAttribute{
			Description: description,
			Optional:    true,
			Computed:    true,
			ElementType: types.StringType,
			Validators: []validator.Set{
				noNullElementsValidator{},
				setvalidator.ValueStringsAre(stringvalidator.RegexMatches(certificateNotBlank, "must not be blank")),
			},
			PlanModifiers: []planmodifier.Set{setplanmodifier.UseNonNullStateForUnknown()},
		}
	}

	return resourceSchema.Schema{
		Description: "This resource manages certificates in Octopus Deploy. Octopus parses the certificate it is given and derives everything else from it, so the identity attributes (`certificate_data_format`, " +
			"`has_private_key`, `is_expired`, `issuer_*`, `not_after`, `not_before`, `self_signed`, `serial_number`, `signature_algorithm_name`, `subject_*`, `subject_alternative_names`, `thumbprint` and `version`) are read " +
			"only. They are usually left out. When one is set, it is only compared, and the plan or the apply fails when the certificate has another value.",
		Attributes: map[string]resourceSchema.Attribute{
			"archived": resourceSchema.StringAttribute{
				Description: "Read only. The date the certificate was archived in Octopus, in UTC (`2006-01-02T15:04:05.000+00:00`), and empty when it is not. Octopus hides an archived certificate from its list, but **deployments can still use it**. An apply that replaces the certificate unarchives it, because Octopus refuses to replace an archived one.",
				Computed:    true,
				Optional:    true,
			},
			"certificate_data": resourceSchema.StringAttribute{
				Description: "The certificate, as PEM text (a `CERTIFICATE` block and usually a `PRIVATE KEY` block) or as the base64 of a DER or PKCS#12 file. In PEM text, Octopus takes the **first** certificate, so put the certificate of the private key before those of its issuers. Octopus does not check that the key belongs to it; the plan warns when it does not. The common name can have at most 64 characters. " +
					"Changing this replaces the certificate and keeps its ID. Octopus keeps the old one, with its private key, as an archived copy until this resource is destroyed. " +
					"Octopus never returns the certificate, so the first apply after an import writes it. When it is replaced in Octopus, the next plan writes this one again.",
				Required:   true,
				Sensitive:  true,
				Validators: []validator.String{stringvalidator.RegexMatches(certificateNotBlank, "must not be blank")},
			},
			"certificate_data_format": getCertificateDataFormatResourceSchema(),
			"environments":            members("The IDs of the environments whose deployments can use this certificate. **A certificate without environments can be used in every environment of the space**, so `[]` opens the certificate instead of closing it, and the plan warns when that happens. When this is left out, the environments that Octopus holds stay. The order and the case of the IDs are not significant."),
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
				Description: "The name of this certificate. It can have at most 200 characters, and must not be `all`. It does not have to be unique, and Octopus keeps surrounding white space.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(certificateNotBlank, "must not be blank"),
					stringvalidator.UTF8LengthAtMost(200),
					stringvalidator.NoneOfCaseInsensitive("all"),
				},
			},
			"not_after": resourceSchema.StringAttribute{
				Description: "The end of the validity period of the certificate, in UTC (`2006-01-02T15:04:05.000+00:00`).",
				Computed:    true,
				Optional:    true,
			},
			"not_before": resourceSchema.StringAttribute{
				Description: "The start of the validity period of the certificate, in UTC (`2006-01-02T15:04:05.000+00:00`).",
				Computed:    true,
				Optional:    true,
			},
			"notes": resourceSchema.StringAttribute{
				Description:   "Notes about the certificate, with at most 10240 characters. When this is left out, the notes that Octopus holds stay. Use `\"\"` to remove them.",
				Computed:      true,
				Optional:      true,
				Validators:    []validator.String{stringvalidator.UTF8LengthAtMost(10240)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			},
			"password": resourceSchema.StringAttribute{
				Description: "The password of `certificate_data`, when it is a PKCS#12 file or a PEM private key that needs one. Octopus never returns it. To change the password, change `certificate_data` to a file with the new password in the same apply.",
				Optional:    true,
				Sensitive:   true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"replaced_by": resourceSchema.StringAttribute{
				Description: "Read only, and empty for a certificate that Terraform manages. Octopus sets it on the archived copy, with an ID such as `Certificates-12-r-A1B2C`, that it keeps of a replaced certificate.",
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
				Description: "The kind of deployments that can use this certificate: with a tenant (`Tenanted`), without one (`Untenanted`) or both (`TenantedOrUntenanted`). When this is left out, `TenantedOrUntenanted` stays, and otherwise the mode is `Tenanted` with `tenants` or `tenant_tags` and `Untenanted` without. `Untenanted` removes the tenants that the configuration does not name, and is refused together with ones that it names. `Tenanted` needs at least one of them.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(
						"Untenanted",
						"TenantedOrUntenanted",
						"Tenanted",
					),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			},
			"tenants": members("The IDs of the tenants whose deployments can use this certificate. When this is left out, the tenants that Octopus holds stay. Use `[]` to remove them. The order and the case of the IDs are not significant."),
			"tenant_tags": resourceSchema.ListAttribute{
				Description: "The canonical names of tenant tags, such as `Region/APAC`. Deployments for a tenant with one of these tags can use this certificate. When this is left out, the tags that Octopus holds are removed. Repeated tags and the case are not significant.",
				Optional:    true,
				ElementType: types.StringType,
				Validators: []validator.List{
					noNullListElementsValidator{},
					listvalidator.ValueStringsAre(stringvalidator.RegexMatches(certificateNotBlank, "must not be blank")),
				},
			},
			"thumbprint": resourceSchema.StringAttribute{
				Description: "The SHA-1 thumbprint of the certificate. When it is set, it is only compared, which guards against using the wrong certificate. Case, colons and white space are not significant. Two certificates in Octopus can have the same thumbprint.",
				Computed:    true,
				Optional:    true,
			},
			"version": resourceSchema.Int64Attribute{
				Description: "The X.509 version of the certificate as Octopus read it - normally 3 - not a revision counter for the record.",
				Computed:    true,
				Optional:    true,
			},
			"space_id": resourceSchema.StringAttribute{
				Description:   "The ID of the space that holds the certificate, such as `Spaces-1`. Defaults to the space of the provider. Changing it replaces the resource. This is refused when Octopus holds `environments` or `tenants` that the configuration does not name, because the new certificate would not have these limits.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{stringvalidator.RegexMatches(certificateSpaceID, "must be the ID of a space, such as Spaces-1")},
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
			},
		},
	}
}
