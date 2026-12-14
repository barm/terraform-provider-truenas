package resources

import (
	"context"
	"fmt"
	"regexp"

	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &PeriodicSnapshotTaskResource{}
	_ resource.ResourceWithConfigure   = &PeriodicSnapshotTaskResource{}
	_ resource.ResourceWithImportState = &PeriodicSnapshotTaskResource{}
)

var timeOfDayRegex = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// SnapshotTaskScheduleBlock is ScheduleBlock plus the daily window in which
// snapshots are taken.
type SnapshotTaskScheduleBlock struct {
	Minute types.String `tfsdk:"minute"`
	Hour   types.String `tfsdk:"hour"`
	Dom    types.String `tfsdk:"dom"`
	Month  types.String `tfsdk:"month"`
	Dow    types.String `tfsdk:"dow"`
	Begin  types.String `tfsdk:"begin"`
	End    types.String `tfsdk:"end"`
}

// PeriodicSnapshotTaskResourceModel describes the resource data model.
type PeriodicSnapshotTaskResourceModel struct {
	ID                types.String               `tfsdk:"id"`
	Dataset           types.String               `tfsdk:"dataset"`
	Recursive         types.Bool                 `tfsdk:"recursive"`
	Exclude           types.List                 `tfsdk:"exclude"`
	LifetimeValue     types.Int64                `tfsdk:"lifetime_value"`
	LifetimeUnit      types.String               `tfsdk:"lifetime_unit"`
	NamingSchema      types.String               `tfsdk:"naming_schema"`
	AllowEmpty        types.Bool                 `tfsdk:"allow_empty"`
	Enabled           types.Bool                 `tfsdk:"enabled"`
	FixateRemovalDate types.Bool                 `tfsdk:"fixate_removal_date"`
	Schedule          *SnapshotTaskScheduleBlock `tfsdk:"schedule"`
}

// PeriodicSnapshotTaskResource manages a periodic snapshot task.
type PeriodicSnapshotTaskResource struct {
	BaseResource
}

// NewPeriodicSnapshotTaskResource creates a new PeriodicSnapshotTaskResource.
func NewPeriodicSnapshotTaskResource() resource.Resource {
	return &PeriodicSnapshotTaskResource{}
}

func (r *PeriodicSnapshotTaskResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_periodic_snapshot_task"
}

func (r *PeriodicSnapshotTaskResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	cronField := func(desc, def string) schema.StringAttribute {
		return schema.StringAttribute{
			Description: desc,
			Optional:    true,
			Computed:    true,
			Default:     stringdefault.StaticString(def),
		}
	}
	timeField := func(desc, def string) schema.StringAttribute {
		return schema.StringAttribute{
			Description: desc,
			Optional:    true,
			Computed:    true,
			Default:     stringdefault.StaticString(def),
			Validators: []validator.String{
				stringvalidator.RegexMatches(timeOfDayRegex, "must be a time of day in HH:MM format"),
			},
		}
	}
	resp.Schema = schema.Schema{
		Description: "Manages a periodic snapshot task, which takes ZFS snapshots of a dataset on a schedule and removes them when they expire.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "Periodic snapshot task ID.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"dataset": schema.StringAttribute{
				Description: "Dataset to snapshot, e.g. `tank/data`.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"recursive": schema.BoolAttribute{
				Description: "Also snapshot child datasets.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"exclude": schema.ListAttribute{
				Description: "Child datasets to exclude from a recursive task.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{})),
			},
			"lifetime_value": schema.Int64Attribute{
				Description: "How long to keep snapshots, in `lifetime_unit`s.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(2),
				Validators:  []validator.Int64{int64validator.AtLeast(1)},
			},
			"lifetime_unit": schema.StringAttribute{
				Description: "Unit of `lifetime_value`: `HOUR`, `DAY`, `WEEK`, `MONTH` or `YEAR`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("WEEK"),
				Validators:  []validator.String{stringvalidator.OneOf("HOUR", "DAY", "WEEK", "MONTH", "YEAR")},
			},
			"naming_schema": schema.StringAttribute{
				Description: "strftime pattern for snapshot names. Must contain `%Y`, `%m`, `%d`, `%H` and `%M`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("auto-%Y-%m-%d_%H-%M"),
			},
			"allow_empty": schema.BoolAttribute{
				Description: "Take snapshots even when nothing changed since the last one.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"enabled": schema.BoolAttribute{
				Description: "Enable the task.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"fixate_removal_date": schema.BoolAttribute{
				Description: "When the retention changes or the task is destroyed, keep the removal date already computed " +
					"for existing snapshots. When false (the default), existing snapshots follow the new retention, and destroying " +
					"the task leaves its snapshots without automatic removal.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
			},
		},
		Blocks: map[string]schema.Block{
			"schedule": schema.SingleNestedBlock{
				Description: "When to take snapshots (cron fields), limited to the `begin`-`end` window of each day.",
				Validators:  []validator.Object{objectvalidator.IsRequired()},
				Attributes: map[string]schema.Attribute{
					"minute": schema.StringAttribute{
						Description: "Minute (0-59 or cron expression).",
						Required:    true,
					},
					"hour": schema.StringAttribute{
						Description: "Hour (0-23 or cron expression).",
						Required:    true,
					},
					"dom":   cronField("Day of month (1-31 or cron expression).", "*"),
					"month": cronField("Month (1-12 or cron expression).", "*"),
					"dow":   cronField("Day of week (1-7, Monday = 1, or cron expression).", "*"),
					"begin": timeField("Start of the daily window (HH:MM).", "00:00"),
					"end":   timeField("End of the daily window (HH:MM).", "23:59"),
				},
			},
		},
	}
}

func buildSnapshotTaskOpts(data *PeriodicSnapshotTaskResourceModel) truenas.CreateSnapshotTaskOpts {
	opts := truenas.CreateSnapshotTaskOpts{
		Dataset:       data.Dataset.ValueString(),
		Recursive:     data.Recursive.ValueBool(),
		Exclude:       listToStrings(data.Exclude),
		LifetimeValue: data.LifetimeValue.ValueInt64(),
		LifetimeUnit:  data.LifetimeUnit.ValueString(),
		NamingSchema:  data.NamingSchema.ValueString(),
		AllowEmpty:    data.AllowEmpty.ValueBool(),
		Enabled:       data.Enabled.ValueBool(),
	}
	if data.Schedule != nil {
		opts.Schedule = truenas.SnapshotTaskSchedule{
			Minute: data.Schedule.Minute.ValueString(),
			Hour:   data.Schedule.Hour.ValueString(),
			Dom:    data.Schedule.Dom.ValueString(),
			Month:  data.Schedule.Month.ValueString(),
			Dow:    data.Schedule.Dow.ValueString(),
			Begin:  data.Schedule.Begin.ValueString(),
			End:    data.Schedule.End.ValueString(),
		}
	}
	return opts
}

func (r *PeriodicSnapshotTaskResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data PeriodicSnapshotTaskResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	task, err := r.services.SnapshotTask.Create(ctx, buildSnapshotTaskOpts(&data))
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Periodic Snapshot Task",
			fmt.Sprintf("Unable to create periodic snapshot task for %q: %s", data.Dataset.ValueString(), err))
		return
	}
	if task == nil {
		resp.Diagnostics.AddError("Periodic Snapshot Task Not Found", "Task was created but no task was returned.")
		return
	}

	mapSnapshotTaskToModel(task, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *PeriodicSnapshotTaskResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data PeriodicSnapshotTaskResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, ok := parseResourceID(data.ID, &resp.Diagnostics)
	if !ok {
		return
	}

	task, err := r.services.SnapshotTask.Get(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Periodic Snapshot Task", fmt.Sprintf("Unable to read periodic snapshot task %d: %s", id, err))
		return
	}
	if task == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	mapSnapshotTaskToModel(task, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *PeriodicSnapshotTaskResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan PeriodicSnapshotTaskResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, ok := parseResourceID(state.ID, &resp.Diagnostics)
	if !ok {
		return
	}

	task, err := r.services.SnapshotTask.Update(ctx, id, truenas.UpdateSnapshotTaskOpts{
		CreateSnapshotTaskOpts: buildSnapshotTaskOpts(&plan),
		FixateRemovalDate:      plan.FixateRemovalDate.ValueBool(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update Periodic Snapshot Task", fmt.Sprintf("Unable to update periodic snapshot task %d: %s", id, err))
		return
	}
	if task == nil {
		resp.Diagnostics.AddError("Periodic Snapshot Task Not Found", "Task was updated but no task was returned.")
		return
	}

	mapSnapshotTaskToModel(task, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete removes the task. Snapshots it already took are kept.
func (r *PeriodicSnapshotTaskResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data PeriodicSnapshotTaskResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, ok := parseResourceID(data.ID, &resp.Diagnostics)
	if !ok {
		return
	}

	if err := r.services.SnapshotTask.Delete(ctx, id, data.FixateRemovalDate.ValueBool()); err != nil {
		resp.Diagnostics.AddError("Unable to Delete Periodic Snapshot Task", fmt.Sprintf("Unable to delete periodic snapshot task %d: %s", id, err))
	}
}

// mapSnapshotTaskToModel copies API fields into the model. fixate_removal_date
// is an operation option, not stored by TrueNAS, so it keeps its planned value
// (false after import).
func mapSnapshotTaskToModel(task *truenas.SnapshotTask, data *PeriodicSnapshotTaskResourceModel) {
	data.ID = types.StringValue(fmt.Sprintf("%d", task.ID))
	data.Dataset = types.StringValue(task.Dataset)
	data.Recursive = types.BoolValue(task.Recursive)
	data.Exclude = stringsToList(task.Exclude)
	data.LifetimeValue = types.Int64Value(task.LifetimeValue)
	data.LifetimeUnit = types.StringValue(task.LifetimeUnit)
	data.NamingSchema = types.StringValue(task.NamingSchema)
	data.AllowEmpty = types.BoolValue(task.AllowEmpty)
	data.Enabled = types.BoolValue(task.Enabled)
	if !known(data.FixateRemovalDate) {
		data.FixateRemovalDate = types.BoolValue(false)
	}
	data.Schedule = &SnapshotTaskScheduleBlock{
		Minute: types.StringValue(task.Schedule.Minute),
		Hour:   types.StringValue(task.Schedule.Hour),
		Dom:    types.StringValue(task.Schedule.Dom),
		Month:  types.StringValue(task.Schedule.Month),
		Dow:    types.StringValue(task.Schedule.Dow),
		Begin:  types.StringValue(task.Schedule.Begin),
		End:    types.StringValue(task.Schedule.End),
	}
}
