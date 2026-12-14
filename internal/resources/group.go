package resources

import (
	"context"
	"fmt"
	"strconv"

	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &GroupResource{}
	_ resource.ResourceWithConfigure   = &GroupResource{}
	_ resource.ResourceWithImportState = &GroupResource{}
)

// GroupResourceModel describes the resource data model.
type GroupResourceModel struct {
	ID                   types.String `tfsdk:"id"`
	GID                  types.Int64  `tfsdk:"gid"`
	Name                 types.String `tfsdk:"name"`
	SMB                  types.Bool   `tfsdk:"smb"`
	SudoCommands         types.List   `tfsdk:"sudo_commands"`
	SudoCommandsNopasswd types.List   `tfsdk:"sudo_commands_nopasswd"`
}

// GroupResource manages a local TrueNAS group.
type GroupResource struct {
	BaseResource
}

// NewGroupResource creates a new GroupResource.
func NewGroupResource() resource.Resource {
	return &GroupResource{}
}

func (r *GroupResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_group"
}

func (r *GroupResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	emptyList := listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{}))
	resp.Schema = schema.Schema{
		Description: "Manages a local group.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Group ID in the TrueNAS database (not the GID). Use this to reference the group from `truenas_user`.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"gid": schema.Int64Attribute{
				Description: "Unix group ID. Assigned automatically when omitted. Changing it forces a new group.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
					int64planmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Group name.",
				Required:    true,
			},
			"smb": schema.BoolAttribute{
				Description: "Allow the group to be used for SMB permissions.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"sudo_commands": schema.ListAttribute{
				Description: "Commands members may run with sudo (password required). Use `[\"ALL\"]` for all commands.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     emptyList,
			},
			"sudo_commands_nopasswd": schema.ListAttribute{
				Description: "Commands members may run with sudo without a password.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     emptyList,
			},
		},
	}
}

func (r *GroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data GroupResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	opts := truenas.CreateGroupOpts{
		Name:                 data.Name.ValueString(),
		SMB:                  data.SMB.ValueBool(),
		SudoCommands:         listToStrings(data.SudoCommands),
		SudoCommandsNopasswd: listToStrings(data.SudoCommandsNopasswd),
	}
	if !data.GID.IsNull() && !data.GID.IsUnknown() {
		opts.GID = data.GID.ValueInt64()
	}

	group, err := r.services.Group.Create(ctx, opts)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Group", fmt.Sprintf("Unable to create group %q: %s", opts.Name, err))
		return
	}
	if group == nil {
		resp.Diagnostics.AddError("Group Not Found", "Group was created but could not be found.")
		return
	}

	mapGroupToModel(group, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *GroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data GroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, ok := parseResourceID(data.ID, &resp.Diagnostics)
	if !ok {
		return
	}

	group, err := r.services.Group.Get(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Group", fmt.Sprintf("Unable to read group %d: %s", id, err))
		return
	}
	if group == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	mapGroupToModel(group, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *GroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan GroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, ok := parseResourceID(state.ID, &resp.Diagnostics)
	if !ok {
		return
	}

	opts := truenas.UpdateGroupOpts{
		Name:                 plan.Name.ValueString(),
		SMB:                  truenas.BoolPtr(plan.SMB.ValueBool()),
		SudoCommands:         listToStrings(plan.SudoCommands),
		SudoCommandsNopasswd: listToStrings(plan.SudoCommandsNopasswd),
	}

	group, err := r.services.Group.Update(ctx, id, opts)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update Group", fmt.Sprintf("Unable to update group %d: %s", id, err))
		return
	}
	if group == nil {
		resp.Diagnostics.AddError("Group Not Found", "Group was updated but could not be found.")
		return
	}

	mapGroupToModel(group, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *GroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data GroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, ok := parseResourceID(data.ID, &resp.Diagnostics)
	if !ok {
		return
	}

	if err := r.services.Group.Delete(ctx, id); err != nil {
		resp.Diagnostics.AddError("Unable to Delete Group", fmt.Sprintf("Unable to delete group %d: %s", id, err))
	}
}

// ImportState accepts either the numeric database ID or the group name.
func (r *GroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, err := strconv.ParseInt(req.ID, 10, 64); err == nil {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
		return
	}

	group, err := r.services.Group.GetByName(ctx, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Import Group", fmt.Sprintf("Unable to look up group %q: %s", req.ID, err))
		return
	}
	if group == nil {
		resp.Diagnostics.AddError("Group Not Found", fmt.Sprintf("No group named %q exists.", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), strconv.FormatInt(group.ID, 10))...)
}

func mapGroupToModel(group *truenas.Group, data *GroupResourceModel) {
	data.ID = types.StringValue(strconv.FormatInt(group.ID, 10))
	data.GID = types.Int64Value(group.GID)
	data.Name = types.StringValue(group.Name)
	data.SMB = types.BoolValue(group.SMB)
	data.SudoCommands = stringsToList(group.SudoCommands)
	data.SudoCommandsNopasswd = stringsToList(group.SudoCommandsNopasswd)
}
