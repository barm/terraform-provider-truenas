package resources

import (
	"context"
	"fmt"
	"strconv"

	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &NFSShareResource{}
	_ resource.ResourceWithConfigure   = &NFSShareResource{}
	_ resource.ResourceWithImportState = &NFSShareResource{}
)

// NFSShareResourceModel describes the resource data model.
type NFSShareResourceModel struct {
	ID              types.String `tfsdk:"id"`
	Path            types.String `tfsdk:"path"`
	Comment         types.String `tfsdk:"comment"`
	Networks        types.Set    `tfsdk:"networks"`
	Hosts           types.Set    `tfsdk:"hosts"`
	ReadOnly        types.Bool   `tfsdk:"read_only"`
	MaprootUser     types.String `tfsdk:"maproot_user"`
	MaprootGroup    types.String `tfsdk:"maproot_group"`
	MapallUser      types.String `tfsdk:"mapall_user"`
	MapallGroup     types.String `tfsdk:"mapall_group"`
	Security        types.Set    `tfsdk:"security"`
	Enabled         types.Bool   `tfsdk:"enabled"`
	ExposeSnapshots types.Bool   `tfsdk:"expose_snapshots"`
}

// NFSShareResource manages an NFS share.
type NFSShareResource struct {
	BaseResource
}

// NewNFSShareResource creates a new NFSShareResource.
func NewNFSShareResource() resource.Resource {
	return &NFSShareResource{}
}

func (r *NFSShareResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_nfs_share"
}

func (r *NFSShareResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	emptySet := setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{}))
	mapping := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{
			Description: desc,
			Optional:    true,
			Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
		}
	}
	resp.Schema = schema.Schema{
		Description: "Manages an NFS share. The NFS service itself is configured with `truenas_nfs_config` and started with `truenas_service`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "NFS share ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"path": schema.StringAttribute{
				Description: "Local path to export, e.g. `/mnt/tank/data`.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"comment": schema.StringAttribute{
				Description: "Comment shown for the share.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"networks": schema.SetAttribute{
				Description: "Networks allowed to mount the share, in CIDR notation (e.g. `192.168.1.0/24`). Empty allows all networks.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     emptySet,
			},
			"hosts": schema.SetAttribute{
				Description: "IP addresses or hostnames allowed to mount the share. Empty allows all hosts.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     emptySet,
			},
			"read_only": schema.BoolAttribute{
				Description: "Export the share read-only.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"maproot_user":  mapping("Map the client's root user to this user. Conflicts with the `mapall_*` attributes."),
			"maproot_group": mapping("Map the client's root group to this group."),
			"mapall_user":   mapping("Map all client users to this user."),
			"mapall_group":  mapping("Map all client groups to this group."),
			"security": schema.SetAttribute{
				Description: "Security flavors: `SYS`, `KRB5`, `KRB5I`, `KRB5P`. Empty uses the server default.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     emptySet,
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(stringvalidator.OneOf("SYS", "KRB5", "KRB5I", "KRB5P")),
				},
			},
			"enabled": schema.BoolAttribute{
				Description: "Enable the share.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"expose_snapshots": schema.BoolAttribute{
				Description: "Expose the dataset's ZFS snapshot directory (Enterprise only; TrueNAS 25.04+).",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
		},
	}
}

func buildNFSShareOpts(data *NFSShareResourceModel) truenas.CreateNFSShareOpts {
	return truenas.CreateNFSShareOpts{
		Path:            data.Path.ValueString(),
		Comment:         data.Comment.ValueString(),
		Networks:        setToStrings(data.Networks),
		Hosts:           setToStrings(data.Hosts),
		ReadOnly:        data.ReadOnly.ValueBool(),
		MaprootUser:     data.MaprootUser.ValueString(),
		MaprootGroup:    data.MaprootGroup.ValueString(),
		MapallUser:      data.MapallUser.ValueString(),
		MapallGroup:     data.MapallGroup.ValueString(),
		Security:        setToStrings(data.Security),
		Enabled:         data.Enabled.ValueBool(),
		ExposeSnapshots: data.ExposeSnapshots.ValueBool(),
	}
}

func (r *NFSShareResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data NFSShareResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	share, err := r.services.NFS.CreateShare(ctx, buildNFSShareOpts(&data))
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create NFS Share", fmt.Sprintf("Unable to create NFS share for %q: %s", data.Path.ValueString(), err))
		return
	}
	if share == nil {
		resp.Diagnostics.AddError("NFS Share Not Found", "NFS share was created but no share was returned.")
		return
	}

	mapNFSShareToModel(share, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *NFSShareResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data NFSShareResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, ok := parseResourceID(data.ID, &resp.Diagnostics)
	if !ok {
		return
	}

	share, err := r.services.NFS.GetShare(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read NFS Share", fmt.Sprintf("Unable to read NFS share %d: %s", id, err))
		return
	}
	if share == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	mapNFSShareToModel(share, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *NFSShareResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan NFSShareResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, ok := parseResourceID(state.ID, &resp.Diagnostics)
	if !ok {
		return
	}

	share, err := r.services.NFS.UpdateShare(ctx, id, buildNFSShareOpts(&plan))
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update NFS Share", fmt.Sprintf("Unable to update NFS share %d: %s", id, err))
		return
	}
	if share == nil {
		resp.Diagnostics.AddError("NFS Share Not Found", "NFS share was updated but no share was returned.")
		return
	}

	mapNFSShareToModel(share, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *NFSShareResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data NFSShareResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, ok := parseResourceID(data.ID, &resp.Diagnostics)
	if !ok {
		return
	}

	if err := r.services.NFS.DeleteShare(ctx, id); err != nil {
		resp.Diagnostics.AddError("Unable to Delete NFS Share", fmt.Sprintf("Unable to delete NFS share %d: %s", id, err))
	}
}

// ImportState accepts either the numeric share ID or the exported path.
func (r *NFSShareResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, err := strconv.ParseInt(req.ID, 10, 64); err == nil {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
		return
	}

	shares, err := r.services.NFS.ListShares(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Import NFS Share", fmt.Sprintf("Unable to list NFS shares: %s", err))
		return
	}
	var matches []truenas.NFSShare
	for _, s := range shares {
		if s.Path == req.ID {
			matches = append(matches, s)
		}
	}
	switch len(matches) {
	case 0:
		resp.Diagnostics.AddError("NFS Share Not Found", fmt.Sprintf("No NFS share exports %q.", req.ID))
	case 1:
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), strconv.FormatInt(matches[0].ID, 10))...)
	default:
		resp.Diagnostics.AddError("Ambiguous NFS Share", fmt.Sprintf("%d NFS shares export %q; import by numeric ID instead.", len(matches), req.ID))
	}
}

func mapNFSShareToModel(share *truenas.NFSShare, data *NFSShareResourceModel) {
	data.ID = types.StringValue(strconv.FormatInt(share.ID, 10))
	data.Path = types.StringValue(share.Path)
	data.Comment = types.StringValue(share.Comment)
	data.Networks = stringsToSet(share.Networks)
	data.Hosts = stringsToSet(share.Hosts)
	data.ReadOnly = types.BoolValue(share.ReadOnly)
	data.MaprootUser = nonEmptyStringValue(share.MaprootUser)
	data.MaprootGroup = nonEmptyStringValue(share.MaprootGroup)
	data.MapallUser = nonEmptyStringValue(share.MapallUser)
	data.MapallGroup = nonEmptyStringValue(share.MapallGroup)
	data.Security = stringsToSet(share.Security)
	data.Enabled = types.BoolValue(share.Enabled)
	data.ExposeSnapshots = types.BoolValue(share.ExposeSnapshots)
}
