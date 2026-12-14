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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &UserResource{}
	_ resource.ResourceWithConfigure      = &UserResource{}
	_ resource.ResourceWithImportState    = &UserResource{}
	_ resource.ResourceWithValidateConfig = &UserResource{}
)

// UserResourceModel describes the resource data model.
type UserResourceModel struct {
	ID                   types.String `tfsdk:"id"`
	UID                  types.Int64  `tfsdk:"uid"`
	Username             types.String `tfsdk:"username"`
	FullName             types.String `tfsdk:"full_name"`
	Email                types.String `tfsdk:"email"`
	Password             types.String `tfsdk:"password"`
	PasswordDisabled     types.Bool   `tfsdk:"password_disabled"`
	GroupID              types.Int64  `tfsdk:"group_id"`
	GroupCreate          types.Bool   `tfsdk:"group_create"`
	Groups               types.Set    `tfsdk:"groups"`
	Home                 types.String `tfsdk:"home"`
	HomeCreate           types.Bool   `tfsdk:"home_create"`
	HomeMode             types.String `tfsdk:"home_mode"`
	Shell                types.String `tfsdk:"shell"`
	SMB                  types.Bool   `tfsdk:"smb"`
	SSHPasswordEnabled   types.Bool   `tfsdk:"ssh_password_enabled"`
	SSHPubKey            types.String `tfsdk:"sshpubkey"`
	Locked               types.Bool   `tfsdk:"locked"`
	SudoCommands         types.List   `tfsdk:"sudo_commands"`
	SudoCommandsNopasswd types.List   `tfsdk:"sudo_commands_nopasswd"`
}

// UserResource manages a local TrueNAS user.
type UserResource struct {
	BaseResource
}

// NewUserResource creates a new UserResource.
func NewUserResource() resource.Resource {
	return &UserResource{}
}

func (r *UserResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

func (r *UserResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	emptyList := listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{}))
	resp.Schema = schema.Schema{
		Description: "Manages a local user.",
		MarkdownDescription: "Manages a local user. The primary group is either an existing group, set with `group_id` " +
			"(for example from a `truenas_group` resource or data source), or a new group named after the user, " +
			"created with `group_create = true`. Exactly one of the two must be set.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "User ID in the TrueNAS database (not the UID).",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"uid": schema.Int64Attribute{
				Description: "Unix user ID. Assigned automatically when omitted. Changing it forces a new user.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
					int64planmodifier.RequiresReplace(),
				},
			},
			"username": schema.StringAttribute{
				Description: "Login name.",
				Required:    true,
			},
			"full_name": schema.StringAttribute{
				Description: "Full name (GECOS).",
				Required:    true,
			},
			"email": schema.StringAttribute{
				Description: "Email address.",
				Optional:    true,
			},
			"password": schema.StringAttribute{
				Description: "Password. Write-only: TrueNAS never returns it, so changes made outside Terraform are not detected. " +
					"Required unless `password_disabled` is true.",
				Optional:  true,
				Sensitive: true,
			},
			"password_disabled": schema.BoolAttribute{
				Description: "Disable password login for the user.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"group_id": schema.Int64Attribute{
				Description: "Database ID (the `id`, not the GID) of an existing group to use as the primary group. " +
					"Conflicts with `group_create`.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"group_create": schema.BoolAttribute{
				Description: "Create a primary group named after the user. The group is deleted with the user. " +
					"Conflicts with `group_id`. Changing it forces a new user.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
				},
			},
			"groups": schema.SetAttribute{
				Description: "Database IDs of auxiliary groups. Note that TrueNAS adds the `builtin_users` group when a user is created with `smb = true`; include it here to avoid a diff.",
				ElementType: types.Int64Type,
				Optional:    true,
				Computed:    true,
				Default:     setdefault.StaticValue(types.SetValueMust(types.Int64Type, []attr.Value{})),
			},
			"home": schema.StringAttribute{
				Description: "Home directory. Defaults to `/var/empty` (no home directory).",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"home_create": schema.BoolAttribute{
				Description: "Create `home` as a new directory named after the user. Only applied when the user is created.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"home_mode": schema.StringAttribute{
				Description: "Permissions (octal, e.g. `700`) to set on the home directory. Write-only: not read back from TrueNAS.",
				Optional:    true,
			},
			"shell": schema.StringAttribute{
				Description: "Login shell, e.g. `/usr/sbin/nologin`. Defaults to the TrueNAS default (`/usr/bin/zsh`).",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"smb": schema.BoolAttribute{
				Description: "Allow the user to authenticate to SMB shares. Requires a password.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"ssh_password_enabled": schema.BoolAttribute{
				Description: "Allow SSH login with the password.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"sshpubkey": schema.StringAttribute{
				Description: "SSH authorized keys for the user.",
				Optional:    true,
			},
			"locked": schema.BoolAttribute{
				Description: "Lock the account.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"sudo_commands": schema.ListAttribute{
				Description: "Commands the user may run with sudo (password required). Use `[\"ALL\"]` for all commands.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     emptyList,
			},
			"sudo_commands_nopasswd": schema.ListAttribute{
				Description: "Commands the user may run with sudo without a password.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     emptyList,
			},
		},
	}
}

// ValidateConfig requires exactly one way of choosing the primary group.
func (r *UserResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data UserResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if data.GroupCreate.IsUnknown() || data.GroupID.IsUnknown() {
		return
	}

	groupCreate := data.GroupCreate.ValueBool()
	hasGroupID := !data.GroupID.IsNull()
	switch {
	case groupCreate && hasGroupID:
		resp.Diagnostics.AddAttributeError(path.Root("group_create"), "Conflicting Primary Group",
			"Set either group_id or group_create = true, not both.")
	case !groupCreate && !hasGroupID:
		resp.Diagnostics.AddAttributeError(path.Root("group_id"), "Missing Primary Group",
			"Set group_id to an existing group, or group_create = true to create one named after the user.")
	}
}

func buildCreateUserOpts(data *UserResourceModel) truenas.CreateUserOpts {
	opts := truenas.CreateUserOpts{
		Username:             data.Username.ValueString(),
		FullName:             data.FullName.ValueString(),
		Email:                data.Email.ValueString(),
		Password:             data.Password.ValueString(),
		PasswordDisabled:     data.PasswordDisabled.ValueBool(),
		GroupCreate:          data.GroupCreate.ValueBool(),
		Groups:               setToInt64s(data.Groups),
		HomeCreate:           data.HomeCreate.ValueBool(),
		HomeMode:             data.HomeMode.ValueString(),
		SMB:                  data.SMB.ValueBool(),
		SSHPasswordEnabled:   data.SSHPasswordEnabled.ValueBool(),
		SSHPubKey:            data.SSHPubKey.ValueString(),
		Locked:               data.Locked.ValueBool(),
		SudoCommands:         listToStrings(data.SudoCommands),
		SudoCommandsNopasswd: listToStrings(data.SudoCommandsNopasswd),
	}
	if known(data.UID) {
		opts.UID = data.UID.ValueInt64()
	}
	if known(data.GroupID) {
		opts.Group = data.GroupID.ValueInt64()
	}
	if known(data.Home) {
		opts.Home = data.Home.ValueString()
	}
	if known(data.Shell) {
		opts.Shell = data.Shell.ValueString()
	}
	return opts
}

// buildUpdateUserOpts sends every managed field. Password is only sent when
// it changed, so an unchanged password does not trigger a password change
// (and a password history entry) on every apply.
func buildUpdateUserOpts(plan, state *UserResourceModel) truenas.UpdateUserOpts {
	opts := truenas.UpdateUserOpts{
		Username:             plan.Username.ValueString(),
		FullName:             plan.FullName.ValueString(),
		Email:                truenas.StringPtr(plan.Email.ValueString()),
		PasswordDisabled:     truenas.BoolPtr(plan.PasswordDisabled.ValueBool()),
		Groups:               setToInt64s(plan.Groups),
		HomeMode:             plan.HomeMode.ValueString(),
		SMB:                  truenas.BoolPtr(plan.SMB.ValueBool()),
		SSHPasswordEnabled:   truenas.BoolPtr(plan.SSHPasswordEnabled.ValueBool()),
		SSHPubKey:            truenas.StringPtr(plan.SSHPubKey.ValueString()),
		Locked:               truenas.BoolPtr(plan.Locked.ValueBool()),
		SudoCommands:         listToStrings(plan.SudoCommands),
		SudoCommandsNopasswd: listToStrings(plan.SudoCommandsNopasswd),
	}
	if !plan.Password.Equal(state.Password) {
		opts.Password = plan.Password.ValueString()
	}
	if known(plan.GroupID) {
		opts.Group = plan.GroupID.ValueInt64()
	}
	if known(plan.Home) {
		opts.Home = plan.Home.ValueString()
	}
	if known(plan.Shell) {
		opts.Shell = plan.Shell.ValueString()
	}
	return opts
}

func (r *UserResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data UserResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	user, err := r.services.User.Create(ctx, buildCreateUserOpts(&data))
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create User", fmt.Sprintf("Unable to create user %q: %s", data.Username.ValueString(), err))
		return
	}
	if user == nil {
		resp.Diagnostics.AddError("User Not Found", "User was created but could not be found.")
		return
	}

	mapUserToModel(user, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *UserResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data UserResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, ok := parseResourceID(data.ID, &resp.Diagnostics)
	if !ok {
		return
	}

	user, err := r.services.User.Get(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read User", fmt.Sprintf("Unable to read user %d: %s", id, err))
		return
	}
	if user == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	mapUserToModel(user, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *UserResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan UserResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, ok := parseResourceID(state.ID, &resp.Diagnostics)
	if !ok {
		return
	}

	user, err := r.services.User.Update(ctx, id, buildUpdateUserOpts(&plan, &state))
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update User", fmt.Sprintf("Unable to update user %d: %s", id, err))
		return
	}
	if user == nil {
		resp.Diagnostics.AddError("User Not Found", "User was updated but could not be found.")
		return
	}

	mapUserToModel(user, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete removes the user. The primary group is deleted with it only when
// this resource created it (group_create = true), so a group managed
// elsewhere, or a builtin group, is never removed.
func (r *UserResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data UserResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, ok := parseResourceID(data.ID, &resp.Diagnostics)
	if !ok {
		return
	}

	if err := r.services.User.Delete(ctx, id, data.GroupCreate.ValueBool()); err != nil {
		resp.Diagnostics.AddError("Unable to Delete User", fmt.Sprintf("Unable to delete user %d: %s", id, err))
	}
}

// ImportState accepts either the numeric database ID or the username.
// Imported users keep their primary group on destroy (group_create = false).
func (r *UserResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id := req.ID
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		user, err := r.services.User.GetByUsername(ctx, req.ID)
		if err != nil {
			resp.Diagnostics.AddError("Unable to Import User", fmt.Sprintf("Unable to look up user %q: %s", req.ID, err))
			return
		}
		if user == nil {
			resp.Diagnostics.AddError("User Not Found", fmt.Sprintf("No user named %q exists.", req.ID))
			return
		}
		id = strconv.FormatInt(user.ID, 10)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("group_create"), false)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("home_create"), false)...)
}

// mapUserToModel copies API fields into the model. password, home_mode and
// home_create are write-only and keep their configured values.
func mapUserToModel(user *truenas.User, data *UserResourceModel) {
	data.ID = types.StringValue(strconv.FormatInt(user.ID, 10))
	data.UID = types.Int64Value(user.UID)
	data.Username = types.StringValue(user.Username)
	data.FullName = types.StringValue(user.FullName)
	data.Email = nonEmptyStringValue(user.Email)
	data.PasswordDisabled = types.BoolValue(user.PasswordDisabled)
	data.GroupID = types.Int64Value(user.GroupID)
	data.Groups = int64sToSet(user.Groups)
	data.Home = types.StringValue(user.Home)
	data.Shell = types.StringValue(user.Shell)
	data.SMB = types.BoolValue(user.SMB)
	data.SSHPasswordEnabled = types.BoolValue(user.SSHPasswordEnabled)
	data.SSHPubKey = nonEmptyStringValue(user.SSHPubKey)
	data.Locked = types.BoolValue(user.Locked)
	data.SudoCommands = stringsToList(user.SudoCommands)
	data.SudoCommandsNopasswd = stringsToList(user.SudoCommandsNopasswd)
	if data.GroupCreate.IsNull() || data.GroupCreate.IsUnknown() {
		data.GroupCreate = types.BoolValue(false)
	}
	if data.HomeCreate.IsNull() || data.HomeCreate.IsUnknown() {
		data.HomeCreate = types.BoolValue(false)
	}
}
