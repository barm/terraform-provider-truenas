package resources

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/deevus/terraform-provider-truenas/internal/services"
	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func testSnapshotTask() *truenas.SnapshotTask {
	return &truenas.SnapshotTask{
		ID: 2, Dataset: "nas/media", Recursive: true, LifetimeValue: 30, LifetimeUnit: "DAY",
		Enabled: true, Exclude: []string{}, NamingSchema: "auto-%Y-%m-%d_%H-%M", AllowEmpty: true,
		Schedule: truenas.SnapshotTaskSchedule{Minute: "0", Hour: "0", Dom: "*", Month: "*", Dow: "*", Begin: "00:00", End: "23:59"},
		State:    "FINISHED",
	}
}

func snapshotTaskModel(id string) PeriodicSnapshotTaskResourceModel {
	m := PeriodicSnapshotTaskResourceModel{
		ID:                types.StringNull(),
		Dataset:           types.StringValue("nas/media"),
		Recursive:         types.BoolValue(true),
		Exclude:           stringsToList(nil),
		LifetimeValue:     types.Int64Value(30),
		LifetimeUnit:      types.StringValue("DAY"),
		NamingSchema:      types.StringValue("auto-%Y-%m-%d_%H-%M"),
		AllowEmpty:        types.BoolValue(true),
		Enabled:           types.BoolValue(true),
		FixateRemovalDate: types.BoolValue(false),
		Schedule: &SnapshotTaskScheduleBlock{
			Minute: types.StringValue("0"), Hour: types.StringValue("0"), Dom: types.StringValue("*"),
			Month: types.StringValue("*"), Dow: types.StringValue("*"),
			Begin: types.StringValue("00:00"), End: types.StringValue("23:59"),
		},
	}
	if id != "" {
		m.ID = types.StringValue(id)
	}
	return m
}

func snapshotTaskResource(svc *truenas.MockSnapshotTaskService) *PeriodicSnapshotTaskResource {
	return &PeriodicSnapshotTaskResource{BaseResource: BaseResource{services: &services.TrueNASServices{SnapshotTask: svc}}}
}

func TestPeriodicSnapshotTaskResource_Basics(t *testing.T) {
	testMetadata(t, NewPeriodicSnapshotTaskResource(), "truenas_periodic_snapshot_task")
	testConfigure(t, NewPeriodicSnapshotTaskResource)
	s := resourceSchemaOf(t, NewPeriodicSnapshotTaskResource())
	if _, ok := s.Blocks["schedule"]; !ok {
		t.Error("expected schedule block")
	}
}

func TestPeriodicSnapshotTaskResource_Create(t *testing.T) {
	var got truenas.CreateSnapshotTaskOpts
	r := snapshotTaskResource(&truenas.MockSnapshotTaskService{
		CreateFunc: func(ctx context.Context, opts truenas.CreateSnapshotTaskOpts) (*truenas.SnapshotTask, error) {
			got = opts
			return testSnapshotTask(), nil
		},
	})
	resp := doCreate(t, r, snapshotTaskModel(""))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	want := truenas.CreateSnapshotTaskOpts{
		Dataset: "nas/media", Recursive: true, Exclude: []string{}, LifetimeValue: 30, LifetimeUnit: "DAY",
		NamingSchema: "auto-%Y-%m-%d_%H-%M", AllowEmpty: true, Enabled: true,
		Schedule: truenas.SnapshotTaskSchedule{Minute: "0", Hour: "0", Dom: "*", Month: "*", Dow: "*", Begin: "00:00", End: "23:59"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected\n%+v\ngot\n%+v", want, got)
	}
	if s := getState[PeriodicSnapshotTaskResourceModel](t, resp.State); s.ID.ValueString() != "2" || s.Schedule == nil {
		t.Errorf("unexpected state %+v", s)
	}
}

func TestPeriodicSnapshotTaskResource_Create_Errors(t *testing.T) {
	for name, fn := range map[string]func(ctx context.Context, opts truenas.CreateSnapshotTaskOpts) (*truenas.SnapshotTask, error){
		"api error": func(ctx context.Context, opts truenas.CreateSnapshotTaskOpts) (*truenas.SnapshotTask, error) {
			return nil, errors.New("boom")
		},
		"nil": func(ctx context.Context, opts truenas.CreateSnapshotTaskOpts) (*truenas.SnapshotTask, error) {
			return nil, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			if resp := doCreate(t, snapshotTaskResource(&truenas.MockSnapshotTaskService{CreateFunc: fn}), snapshotTaskModel("")); !resp.Diagnostics.HasError() {
				t.Fatal("expected error")
			}
		})
	}
}

func TestBuildSnapshotTaskOpts_NoSchedule(t *testing.T) {
	m := snapshotTaskModel("")
	m.Schedule = nil
	if opts := buildSnapshotTaskOpts(&m); opts.Schedule != (truenas.SnapshotTaskSchedule{}) {
		t.Errorf("expected empty schedule, got %+v", opts.Schedule)
	}
}

func TestPeriodicSnapshotTaskResource_Read(t *testing.T) {
	r := snapshotTaskResource(&truenas.MockSnapshotTaskService{
		GetFunc: func(ctx context.Context, id int64) (*truenas.SnapshotTask, error) {
			task := testSnapshotTask()
			task.LifetimeValue = 14
			return task, nil
		},
	})
	state := snapshotTaskModel("2")
	state.FixateRemovalDate = types.BoolNull() // as after import
	resp := doRead(t, r, state)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	s := getState[PeriodicSnapshotTaskResourceModel](t, resp.State)
	if s.LifetimeValue.ValueInt64() != 14 || s.FixateRemovalDate.IsNull() || s.FixateRemovalDate.ValueBool() {
		t.Errorf("unexpected state %+v", s)
	}
}

func TestPeriodicSnapshotTaskResource_Read_GoneAndErrors(t *testing.T) {
	if resp := doRead(t, snapshotTaskResource(&truenas.MockSnapshotTaskService{}), snapshotTaskModel("2")); resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Error("expected resource removed")
	}
	r := snapshotTaskResource(&truenas.MockSnapshotTaskService{
		GetFunc: func(ctx context.Context, id int64) (*truenas.SnapshotTask, error) { return nil, errors.New("boom") },
	})
	if resp := doRead(t, r, snapshotTaskModel("2")); !resp.Diagnostics.HasError() {
		t.Error("expected API error")
	}
	if resp := doRead(t, r, snapshotTaskModel("x")); !resp.Diagnostics.HasError() {
		t.Error("expected invalid ID error")
	}
}

func TestPeriodicSnapshotTaskResource_Update(t *testing.T) {
	var gotID int64
	var got truenas.UpdateSnapshotTaskOpts
	r := snapshotTaskResource(&truenas.MockSnapshotTaskService{
		UpdateFunc: func(ctx context.Context, id int64, opts truenas.UpdateSnapshotTaskOpts) (*truenas.SnapshotTask, error) {
			gotID, got = id, opts
			task := testSnapshotTask()
			task.LifetimeValue = 60
			return task, nil
		},
	})
	plan := snapshotTaskModel("2")
	plan.LifetimeValue = types.Int64Value(60)
	plan.FixateRemovalDate = types.BoolValue(true)
	resp := doUpdate(t, r, snapshotTaskModel("2"), plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if gotID != 2 || got.LifetimeValue != 60 || !got.FixateRemovalDate {
		t.Errorf("unexpected update id=%d opts=%+v", gotID, got)
	}
	if s := getState[PeriodicSnapshotTaskResourceModel](t, resp.State); s.LifetimeValue.ValueInt64() != 60 || !s.FixateRemovalDate.ValueBool() {
		t.Errorf("unexpected state %+v", s)
	}
}

func TestPeriodicSnapshotTaskResource_Update_Errors(t *testing.T) {
	for name, fn := range map[string]func(ctx context.Context, id int64, opts truenas.UpdateSnapshotTaskOpts) (*truenas.SnapshotTask, error){
		"api error": func(ctx context.Context, id int64, opts truenas.UpdateSnapshotTaskOpts) (*truenas.SnapshotTask, error) {
			return nil, errors.New("boom")
		},
		"nil": func(ctx context.Context, id int64, opts truenas.UpdateSnapshotTaskOpts) (*truenas.SnapshotTask, error) {
			return nil, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			if resp := doUpdate(t, snapshotTaskResource(&truenas.MockSnapshotTaskService{UpdateFunc: fn}), snapshotTaskModel("2"), snapshotTaskModel("2")); !resp.Diagnostics.HasError() {
				t.Fatal("expected error")
			}
		})
	}
	if resp := doUpdate(t, snapshotTaskResource(&truenas.MockSnapshotTaskService{}), snapshotTaskModel("x"), snapshotTaskModel("x")); !resp.Diagnostics.HasError() {
		t.Error("expected invalid ID error")
	}
}

func TestPeriodicSnapshotTaskResource_Delete(t *testing.T) {
	var gotID int64
	var gotFixate bool
	r := snapshotTaskResource(&truenas.MockSnapshotTaskService{
		DeleteFunc: func(ctx context.Context, id int64, fixate bool) error {
			gotID, gotFixate = id, fixate
			return nil
		},
	})
	state := snapshotTaskModel("2")
	state.FixateRemovalDate = types.BoolValue(true)
	if resp := doDelete(t, r, state); resp.Diagnostics.HasError() || gotID != 2 || !gotFixate {
		t.Fatalf("unexpected result %v id=%d fixate=%v", resp.Diagnostics, gotID, gotFixate)
	}

	r = snapshotTaskResource(&truenas.MockSnapshotTaskService{
		DeleteFunc: func(ctx context.Context, id int64, fixate bool) error { return errors.New("boom") },
	})
	if resp := doDelete(t, r, snapshotTaskModel("2")); !resp.Diagnostics.HasError() {
		t.Error("expected API error")
	}
	if resp := doDelete(t, r, snapshotTaskModel("x")); !resp.Diagnostics.HasError() {
		t.Error("expected invalid ID error")
	}
}

func TestPeriodicSnapshotTaskResource_ImportState(t *testing.T) {
	resp := doImport(t, snapshotTaskResource(&truenas.MockSnapshotTaskService{}), "2")
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if got := getState[PeriodicSnapshotTaskResourceModel](t, resp.State).ID.ValueString(); got != "2" {
		t.Errorf("expected id 2, got %q", got)
	}
}
