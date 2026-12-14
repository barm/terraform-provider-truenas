package resources

import (
	"context"
	"fmt"

	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &ServiceResource{}
	_ resource.ResourceWithConfigure   = &ServiceResource{}
	_ resource.ResourceWithImportState = &ServiceResource{}
)

// ServiceResourceModel describes the resource data model.
type ServiceResourceModel struct {
	ID      types.String `tfsdk:"id"`
	Service types.String `tfsdk:"service"`
	Enable  types.Bool   `tfsdk:"enable"`
	Running types.Bool   `tfsdk:"running"`
	State   types.String `tfsdk:"state"`
}

// ServiceResource manages whether a system service starts on boot and
// whether it is running.
type ServiceResource struct {
	BaseResource
}

// NewServiceResource creates a new ServiceResource.
func NewServiceResource() resource.Resource {
	return &ServiceResource{}
}

func (r *ServiceResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service"
}

func (r *ServiceResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a system service (such as `nfs`, `cifs` or `ssh`): whether it starts on boot and whether it is running. " +
			"Services always exist, so creating this resource adopts the service and destroying it only removes it from state, " +
			"leaving the service as it is.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "The service name.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"service": schema.StringAttribute{
				Description: "Service name, e.g. `nfs`, `cifs`, `ssh`, `ups`, `snmp`, `ftp`, `iscsitarget`. Changing it forces a new resource.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"enable": schema.BoolAttribute{
				Description:   "Start the service on boot. Left unchanged when unset.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"running": schema.BoolAttribute{
				Description:   "Whether the service should be running. The service is started or stopped to match. Left unchanged when unset.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"state": schema.StringAttribute{
				Description: "Current state reported by TrueNAS, e.g. `RUNNING` or `STOPPED`.",
				Computed:    true,
			},
		},
	}
}

// reconcile brings the service's boot setting and running state in line with
// the plan and stores the result in data.
func (r *ServiceResource) reconcile(ctx context.Context, data *ServiceResourceModel) error {
	name := data.Service.ValueString()

	svc, err := r.services.Service.Get(ctx, name)
	if err != nil {
		return fmt.Errorf("unable to read service %q: %w", name, err)
	}
	if svc == nil {
		return fmt.Errorf("service %q does not exist", name)
	}

	if known(data.Enable) && data.Enable.ValueBool() != svc.Enable {
		if err := r.services.Service.SetEnable(ctx, name, data.Enable.ValueBool()); err != nil {
			return fmt.Errorf("unable to set boot setting of service %q: %w", name, err)
		}
	}

	if known(data.Running) && data.Running.ValueBool() != svc.Running() {
		if data.Running.ValueBool() {
			err = r.services.Service.Start(ctx, name)
		} else {
			err = r.services.Service.Stop(ctx, name)
		}
		if err != nil {
			return fmt.Errorf("unable to change running state of service %q: %w", name, err)
		}
	}

	svc, err = r.services.Service.Get(ctx, name)
	if err != nil {
		return fmt.Errorf("unable to read service %q: %w", name, err)
	}
	if svc == nil {
		return fmt.Errorf("service %q does not exist", name)
	}
	mapServiceToModel(svc, data)
	return nil
}

func (r *ServiceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ServiceResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.reconcile(ctx, &data); err != nil {
		resp.Diagnostics.AddError("Unable to Manage Service", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ServiceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ServiceResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := data.ID.ValueString()
	svc, err := r.services.Service.Get(ctx, name)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Service", fmt.Sprintf("Unable to read service %q: %s", name, err))
		return
	}
	if svc == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	mapServiceToModel(svc, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ServiceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ServiceResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.reconcile(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("Unable to Manage Service", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete only removes the resource from state: the service keeps running
// (or not) and keeps its boot setting.
func (r *ServiceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
}

// ImportState takes the service name, e.g. "nfs".
func (r *ServiceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("service"), req.ID)...)
}

func mapServiceToModel(svc *truenas.Service, data *ServiceResourceModel) {
	data.ID = types.StringValue(svc.Name)
	data.Service = types.StringValue(svc.Name)
	data.Enable = types.BoolValue(svc.Enable)
	data.Running = types.BoolValue(svc.Running())
	data.State = types.StringValue(svc.State)
}
