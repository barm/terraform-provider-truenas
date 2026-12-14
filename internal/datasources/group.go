package datasources

import (
	"context"
	"fmt"
	"strconv"

	"github.com/deevus/terraform-provider-truenas/internal/services"
	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource                     = &GroupDataSource{}
	_ datasource.DataSourceWithConfigure        = &GroupDataSource{}
	_ datasource.DataSourceWithConfigValidators = &GroupDataSource{}
)

// GroupDataSource looks up an existing group, including builtin ones.
type GroupDataSource struct {
	services *services.TrueNASServices
}

// GroupDataSourceModel describes the data source data model.
type GroupDataSourceModel struct {
	ID      types.String `tfsdk:"id"`
	GID     types.Int64  `tfsdk:"gid"`
	Name    types.String `tfsdk:"name"`
	Builtin types.Bool   `tfsdk:"builtin"`
	SMB     types.Bool   `tfsdk:"smb"`
	Users   types.Set    `tfsdk:"users"`
}

// NewGroupDataSource creates a new GroupDataSource.
func NewGroupDataSource() datasource.DataSource {
	return &GroupDataSource{}
}

func (d *GroupDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_group"
}

func (d *GroupDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up an existing group, including builtin groups, by name or GID. " +
			"Use its `id` as `group_id` or in `groups` of a `truenas_user`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Group ID in the TrueNAS database (not the GID).",
				Computed:    true,
			},
			"gid": schema.Int64Attribute{
				Description: "Unix group ID to look up. Conflicts with `name`.",
				Optional:    true,
				Computed:    true,
			},
			"name": schema.StringAttribute{
				Description: "Group name to look up. Conflicts with `gid`.",
				Optional:    true,
				Computed:    true,
			},
			"builtin": schema.BoolAttribute{
				Description: "Whether the group is a builtin system group.",
				Computed:    true,
			},
			"smb": schema.BoolAttribute{
				Description: "Whether the group may be used for SMB permissions.",
				Computed:    true,
			},
			"users": schema.SetAttribute{
				Description: "Database IDs of the group's members.",
				ElementType: types.Int64Type,
				Computed:    true,
			},
		},
	}
}

func (d *GroupDataSource) ConfigValidators(ctx context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(path.MatchRoot("name"), path.MatchRoot("gid")),
	}
}

func (d *GroupDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	s, ok := req.ProviderData.(*services.TrueNASServices)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *services.TrueNASServices, got: %T.", req.ProviderData),
		)
		return
	}

	d.services = s
}

func (d *GroupDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data GroupDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var (
		group *truenas.Group
		err   error
		desc  string
	)
	if !data.Name.IsNull() {
		desc = fmt.Sprintf("name %q", data.Name.ValueString())
		group, err = d.services.Group.GetByName(ctx, data.Name.ValueString())
	} else {
		desc = fmt.Sprintf("GID %d", data.GID.ValueInt64())
		group, err = d.services.Group.GetByGID(ctx, data.GID.ValueInt64())
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Group", fmt.Sprintf("Unable to look up group with %s: %s", desc, err))
		return
	}
	if group == nil {
		resp.Diagnostics.AddError("Group Not Found", fmt.Sprintf("No group with %s exists.", desc))
		return
	}

	data.ID = types.StringValue(strconv.FormatInt(group.ID, 10))
	data.GID = types.Int64Value(group.GID)
	data.Name = types.StringValue(group.Name)
	data.Builtin = types.BoolValue(group.Builtin)
	data.SMB = types.BoolValue(group.SMB)
	users, diags := types.SetValueFrom(ctx, types.Int64Type, nonNilInt64s(group.Users))
	resp.Diagnostics.Append(diags...)
	data.Users = users

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func nonNilInt64s(v []int64) []int64 {
	if v == nil {
		return []int64{}
	}
	return v
}
