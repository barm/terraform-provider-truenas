package resources

import (
	"context"
	"fmt"

	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const nfsConfigID = "nfs_config"

var (
	_ resource.Resource                = &NFSConfigResource{}
	_ resource.ResourceWithConfigure   = &NFSConfigResource{}
	_ resource.ResourceWithImportState = &NFSConfigResource{}
)

// NFSConfigResourceModel describes the resource data model.
type NFSConfigResourceModel struct {
	ID              types.String `tfsdk:"id"`
	Servers         types.Int64  `tfsdk:"servers"`
	AllowNonroot    types.Bool   `tfsdk:"allow_nonroot"`
	Protocols       types.Set    `tfsdk:"protocols"`
	V4Krb           types.Bool   `tfsdk:"v4_krb"`
	V4Domain        types.String `tfsdk:"v4_domain"`
	Bindip          types.Set    `tfsdk:"bindip"`
	MountdPort      types.Int64  `tfsdk:"mountd_port"`
	RpcstatdPort    types.Int64  `tfsdk:"rpcstatd_port"`
	RpclockdPort    types.Int64  `tfsdk:"rpclockd_port"`
	MountdLog       types.Bool   `tfsdk:"mountd_log"`
	StatdLockdLog   types.Bool   `tfsdk:"statd_lockd_log"`
	UserdManageGids types.Bool   `tfsdk:"userd_manage_gids"`
	RDMA            types.Bool   `tfsdk:"rdma"`
	ManagedNfsd     types.Bool   `tfsdk:"managed_nfsd"`
}

// NFSConfigResource manages the NFS service configuration (a singleton).
type NFSConfigResource struct {
	BaseResource
}

// NewNFSConfigResource creates a new NFSConfigResource.
func NewNFSConfigResource() resource.Resource {
	return &NFSConfigResource{}
}

func (r *NFSConfigResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_nfs_config"
}

func (r *NFSConfigResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	optBool := func(desc string) schema.BoolAttribute {
		return schema.BoolAttribute{
			Description:   desc,
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		}
	}
	port := func(desc string) schema.Int64Attribute {
		return schema.Int64Attribute{
			Description:   desc + " Set to 0 to let the server choose.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			Validators:    []validator.Int64{int64validator.Between(0, 65535)},
		}
	}
	resp.Schema = schema.Schema{
		Description: "Manages the NFS service configuration. This is a singleton: declare it at most once. " +
			"Attributes left unset keep their current value on the server. Destroying the resource only removes it " +
			"from state; the configuration on the server is left as it is. Start the service with `truenas_service`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "Resource ID (always `nfs_config`).",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"servers": schema.Int64Attribute{
				Description:   "Number of nfsd threads (1-256). Set to 0 to let the server manage the count.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
				Validators:    []validator.Int64{int64validator.Between(0, 256)},
			},
			"allow_nonroot": optBool("Allow mount requests from non-root (unprivileged, port > 1024) clients; the `insecure` export option."),
			"protocols": schema.SetAttribute{
				Description:   "Enabled NFS protocol versions: `NFSV3`, `NFSV4`, or both.",
				ElementType:   types.StringType,
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					setvalidator.ValueStringsAre(stringvalidator.OneOf("NFSV3", "NFSV4")),
				},
			},
			"v4_krb": optBool("Require Kerberos authentication for NFSv4."),
			"v4_domain": schema.StringAttribute{
				Description:   "NFSv4 ID-mapping domain.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"bindip": schema.SetAttribute{
				Description:   "Server IP addresses to listen on. Empty listens on all addresses.",
				ElementType:   types.StringType,
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
			},
			"mountd_port":       port("Port for mountd."),
			"rpcstatd_port":     port("Port for rpc.statd."),
			"rpclockd_port":     port("Port for rpc.lockd."),
			"mountd_log":        optBool("Log mountd requests."),
			"statd_lockd_log":   optBool("Log rpc.statd and rpc.lockd."),
			"userd_manage_gids": optBool("Let the server resolve group membership (needed for users in more than 16 groups)."),
			"rdma":              optBool("Enable NFS over RDMA (needs an RDMA-capable NIC)."),
			"managed_nfsd": schema.BoolAttribute{
				Description: "Whether the server manages the number of nfsd threads (`servers` is unset).",
				Computed:    true,
			},
		},
	}
}

func optInt64(v types.Int64) *int64 {
	if !known(v) {
		return nil
	}
	return truenas.Int64Ptr(v.ValueInt64())
}

func optBool(v types.Bool) *bool {
	if !known(v) {
		return nil
	}
	return truenas.BoolPtr(v.ValueBool())
}

func optString(v types.String) *string {
	if !known(v) {
		return nil
	}
	return truenas.StringPtr(v.ValueString())
}

// buildNFSConfigOpts sends only the attributes whose value is known in the plan.
func buildNFSConfigOpts(data *NFSConfigResourceModel) truenas.UpdateNFSConfigOpts {
	return truenas.UpdateNFSConfigOpts{
		Servers:         optInt64(data.Servers),
		AllowNonroot:    optBool(data.AllowNonroot),
		Protocols:       setToStrings(data.Protocols),
		V4Krb:           optBool(data.V4Krb),
		V4Domain:        optString(data.V4Domain),
		Bindip:          setToStrings(data.Bindip),
		MountdPort:      optInt64(data.MountdPort),
		RpcstatdPort:    optInt64(data.RpcstatdPort),
		RpclockdPort:    optInt64(data.RpclockdPort),
		MountdLog:       optBool(data.MountdLog),
		StatdLockdLog:   optBool(data.StatdLockdLog),
		UserdManageGids: optBool(data.UserdManageGids),
		RDMA:            optBool(data.RDMA),
	}
}

func (r *NFSConfigResource) apply(ctx context.Context, data *NFSConfigResourceModel) error {
	cfg, err := r.services.NFS.UpdateConfig(ctx, buildNFSConfigOpts(data))
	if err != nil {
		return err
	}
	if cfg == nil {
		return fmt.Errorf("no configuration returned")
	}
	mapNFSConfigToModel(cfg, data)
	return nil
}

func (r *NFSConfigResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data NFSConfigResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.apply(ctx, &data); err != nil {
		resp.Diagnostics.AddError("Unable to Configure NFS", fmt.Sprintf("Unable to update NFS configuration: %s", err))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *NFSConfigResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data NFSConfigResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	cfg, err := r.services.NFS.GetConfig(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read NFS Configuration", err.Error())
		return
	}
	if cfg == nil {
		resp.Diagnostics.AddError("Unable to Read NFS Configuration", "No configuration returned.")
		return
	}

	mapNFSConfigToModel(cfg, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *NFSConfigResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan NFSConfigResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.apply(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("Unable to Configure NFS", fmt.Sprintf("Unable to update NFS configuration: %s", err))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete only removes the resource from state; the server keeps its NFS
// configuration so that existing clients are not disrupted.
func (r *NFSConfigResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
}

func (r *NFSConfigResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != nfsConfigID {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("Expected import ID %q, got %q. This resource is a singleton.", nfsConfigID, req.ID),
		)
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func mapNFSConfigToModel(cfg *truenas.NFSConfig, data *NFSConfigResourceModel) {
	data.ID = types.StringValue(nfsConfigID)
	data.Servers = types.Int64Value(cfg.Servers)
	data.AllowNonroot = types.BoolValue(cfg.AllowNonroot)
	data.Protocols = stringsToSet(cfg.Protocols)
	data.V4Krb = types.BoolValue(cfg.V4Krb)
	data.V4Domain = types.StringValue(cfg.V4Domain)
	data.Bindip = stringsToSet(cfg.Bindip)
	data.MountdPort = types.Int64Value(cfg.MountdPort)
	data.RpcstatdPort = types.Int64Value(cfg.RpcstatdPort)
	data.RpclockdPort = types.Int64Value(cfg.RpclockdPort)
	data.MountdLog = types.BoolValue(cfg.MountdLog)
	data.StatdLockdLog = types.BoolValue(cfg.StatdLockdLog)
	data.UserdManageGids = types.BoolValue(cfg.UserdManageGids)
	data.RDMA = types.BoolValue(cfg.RDMA)
	data.ManagedNfsd = types.BoolValue(cfg.ManagedNfsd)
}
