package provider

import (
	"context"
	"fmt"

	golibvirt "github.com/digitalocean/go-libvirt"
	"github.com/dmacvicar/terraform-provider-libvirt/v2/internal/generated"
	"github.com/dmacvicar/terraform-provider-libvirt/v2/internal/libvirt"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &DomainDataSource{}

// NewDomainDataSource creates a new domain data source.
func NewDomainDataSource() datasource.DataSource {
	return &DomainDataSource{}
}

// DomainDataSource reads the XML definition of an existing libvirt domain.
type DomainDataSource struct {
	client *libvirt.Client
}

// DomainDataSourceModel embeds the generated domain model and adds lookup flags.
type DomainDataSourceModel struct {
	generated.DomainModel

	Inactive types.Bool `tfsdk:"inactive"`
}

func (d *DomainDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain"
}

func (d *DomainDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	overrides := map[string]schema.Attribute{
		"name": schema.StringAttribute{
			MarkdownDescription: "Name of the domain to look up. Exactly one of `name` or `uuid` must be set.",
			Optional:            true,
			Computed:            true,
			Validators: []validator.String{
				stringvalidator.ExactlyOneOf(path.MatchRoot("uuid")),
			},
		},
		"uuid": schema.StringAttribute{
			MarkdownDescription: "UUID of the domain to look up. Exactly one of `name` or `uuid` must be set.",
			Optional:            true,
			Computed:            true,
		},
		"inactive": schema.BoolAttribute{
			MarkdownDescription: "Read the persistent (inactive) domain definition instead of the live one. " +
				"Corresponds to the `VIR_DOMAIN_XML_INACTIVE` flag. Defaults to `false`.",
			Optional: true,
		},
	}

	schemaDef := generated.DomainDataSourceSchema(overrides)
	schemaDef.Description = "Reads the definition of an existing libvirt domain (virtual machine)."
	schemaDef.MarkdownDescription = `
Reads the definition of an existing libvirt domain (virtual machine).

All attributes mirror the [libvirt domain XML schema](https://libvirt.org/formatdomain.html) and are
populated from the domain XML as reported by libvirt. Security-sensitive information (such as graphics
passwords) is never requested.
`
	resp.Schema = schemaDef
}

func (d *DomainDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*libvirt.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *libvirt.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	d.client = client
}

func (d *DomainDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config DomainDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var domain golibvirt.Domain
	var err error
	var identifier string
	if !config.UUID.IsNull() {
		identifier = config.UUID.ValueString()
		domain, err = d.client.LookupDomainByUUID(identifier)
	} else {
		identifier = config.Name.ValueString()
		domain, err = d.client.Libvirt().DomainLookupByName(identifier)
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Domain Not Found",
			fmt.Sprintf("Unable to find domain '%s': %s", identifier, err),
		)
		return
	}

	var flags golibvirt.DomainXMLFlags
	if config.Inactive.ValueBool() {
		flags |= golibvirt.DomainXMLInactive
	}

	xmlDesc, err := d.client.Libvirt().DomainGetXMLDesc(domain, flags)
	if err != nil {
		resp.Diagnostics.AddError(
			"Failed to Read Domain",
			"Failed to get domain XML: "+err.Error(),
		)
		return
	}

	parsedDomain, err := libvirt.UnmarshalDomainXML(xmlDesc)
	if err != nil {
		resp.Diagnostics.AddError(
			"Failed to Parse Domain XML",
			"Failed to parse domain XML from libvirt: "+err.Error(),
		)
		return
	}

	model, err := generated.DomainFromXML(ctx, parsedDomain, nil)
	if err != nil {
		resp.Diagnostics.AddError(
			"Failed to Convert Domain",
			"Failed to convert domain XML to state: "+err.Error(),
		)
		return
	}

	state := DomainDataSourceModel{
		DomainModel: *model,
		Inactive:    config.Inactive,
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
