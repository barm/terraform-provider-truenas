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

// fakeServices is a small in-memory service manager backing a MockServiceService.
type fakeServices struct {
	svc   truenas.Service
	calls []string
	errOn string
	gone  bool
}

func (f *fakeServices) mock() *truenas.MockServiceService {
	fail := func(op string) error {
		if f.errOn == op {
			return errors.New("boom")
		}
		return nil
	}
	return &truenas.MockServiceService{
		GetFunc: func(ctx context.Context, name string) (*truenas.Service, error) {
			if err := fail("get"); err != nil {
				return nil, err
			}
			if f.gone || name != f.svc.Name {
				return nil, nil
			}
			s := f.svc
			return &s, nil
		},
		SetEnableFunc: func(ctx context.Context, name string, enable bool) error {
			f.calls = append(f.calls, "enable")
			if err := fail("enable"); err != nil {
				return err
			}
			f.svc.Enable = enable
			return nil
		},
		StartFunc: func(ctx context.Context, name string) error {
			f.calls = append(f.calls, "start")
			if err := fail("start"); err != nil {
				return err
			}
			f.svc.State = truenas.ServiceStateRunning
			return nil
		},
		StopFunc: func(ctx context.Context, name string) error {
			f.calls = append(f.calls, "stop")
			if err := fail("stop"); err != nil {
				return err
			}
			f.svc.State = truenas.ServiceStateStopped
			return nil
		},
	}
}

func stoppedNFS() *fakeServices {
	return &fakeServices{svc: truenas.Service{ID: 9, Name: "nfs", Enable: false, State: truenas.ServiceStateStopped}}
}

func serviceResource(f *fakeServices) *ServiceResource {
	return &ServiceResource{BaseResource: BaseResource{services: &services.TrueNASServices{Service: f.mock()}}}
}

func servicePlan(enable, running types.Bool) ServiceResourceModel {
	return ServiceResourceModel{
		ID:      types.StringUnknown(),
		Service: types.StringValue("nfs"),
		Enable:  enable,
		Running: running,
		State:   types.StringUnknown(),
	}
}

func serviceState(enable, running bool, state string) ServiceResourceModel {
	return ServiceResourceModel{
		ID:      types.StringValue("nfs"),
		Service: types.StringValue("nfs"),
		Enable:  types.BoolValue(enable),
		Running: types.BoolValue(running),
		State:   types.StringValue(state),
	}
}

func TestServiceResource_Basics(t *testing.T) {
	testMetadata(t, NewServiceResource(), "truenas_service")
	testConfigure(t, NewServiceResource)
	resourceSchemaOf(t, NewServiceResource())
}

func TestServiceResource_Create_EnablesAndStarts(t *testing.T) {
	f := stoppedNFS()
	resp := doCreate(t, serviceResource(f), servicePlan(types.BoolValue(true), types.BoolValue(true)))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if !reflect.DeepEqual(f.calls, []string{"enable", "start"}) {
		t.Errorf("unexpected calls %v", f.calls)
	}
	s := getState[ServiceResourceModel](t, resp.State)
	if s.ID.ValueString() != "nfs" || !s.Enable.ValueBool() || !s.Running.ValueBool() || s.State.ValueString() != "RUNNING" {
		t.Errorf("unexpected state %+v", s)
	}
}

func TestServiceResource_Create_UnsetLeavesAlone(t *testing.T) {
	f := stoppedNFS()
	resp := doCreate(t, serviceResource(f), servicePlan(types.BoolUnknown(), types.BoolUnknown()))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if len(f.calls) != 0 {
		t.Errorf("expected no changes, got %v", f.calls)
	}
	if s := getState[ServiceResourceModel](t, resp.State); s.Running.ValueBool() || s.Enable.ValueBool() {
		t.Errorf("expected current values adopted, got %+v", s)
	}
}

func TestServiceResource_Create_Errors(t *testing.T) {
	tests := []struct {
		name  string
		errOn string
		gone  bool
	}{
		{"get fails", "get", false},
		{"no such service", "", true},
		{"enable fails", "enable", false},
		{"start fails", "start", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := stoppedNFS()
			f.errOn, f.gone = tt.errOn, tt.gone
			if resp := doCreate(t, serviceResource(f), servicePlan(types.BoolValue(true), types.BoolValue(true))); !resp.Diagnostics.HasError() {
				t.Fatal("expected error")
			}
		})
	}
}

func TestServiceResource_Reconcile_RereadErrors(t *testing.T) {
	// The service disappears or the re-read fails after the change.
	for _, errOn := range []string{"get", ""} {
		f := stoppedNFS()
		mock := f.mock()
		calls := 0
		get := mock.GetFunc
		mock.GetFunc = func(ctx context.Context, name string) (*truenas.Service, error) {
			calls++
			if calls == 2 {
				if errOn == "get" {
					return nil, errors.New("boom")
				}
				return nil, nil
			}
			return get(ctx, name)
		}
		r := &ServiceResource{BaseResource: BaseResource{services: &services.TrueNASServices{Service: mock}}}
		if resp := doCreate(t, r, servicePlan(types.BoolValue(true), types.BoolUnknown())); !resp.Diagnostics.HasError() {
			t.Errorf("errOn=%q: expected error", errOn)
		}
	}
}

func TestServiceResource_Update_Stops(t *testing.T) {
	f := stoppedNFS()
	f.svc.Enable, f.svc.State = true, truenas.ServiceStateRunning
	resp := doUpdate(t, serviceResource(f), serviceState(true, true, "RUNNING"), servicePlan(types.BoolValue(true), types.BoolValue(false)))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if !reflect.DeepEqual(f.calls, []string{"stop"}) {
		t.Errorf("unexpected calls %v", f.calls)
	}
	if s := getState[ServiceResourceModel](t, resp.State); s.Running.ValueBool() || s.State.ValueString() != "STOPPED" {
		t.Errorf("unexpected state %+v", s)
	}

	f = stoppedNFS()
	f.svc.State, f.errOn = truenas.ServiceStateRunning, "stop"
	if resp := doUpdate(t, serviceResource(f), serviceState(false, true, "RUNNING"), servicePlan(types.BoolValue(false), types.BoolValue(false))); !resp.Diagnostics.HasError() {
		t.Error("expected stop error")
	}
}

func TestServiceResource_Read(t *testing.T) {
	f := stoppedNFS()
	resp := doRead(t, serviceResource(f), serviceState(true, true, "RUNNING"))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if s := getState[ServiceResourceModel](t, resp.State); s.Running.ValueBool() || s.Enable.ValueBool() {
		t.Errorf("expected drift read, got %+v", s)
	}

	f.gone = true
	if resp := doRead(t, serviceResource(f), serviceState(true, true, "RUNNING")); resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Error("expected resource removed")
	}

	f = stoppedNFS()
	f.errOn = "get"
	if resp := doRead(t, serviceResource(f), serviceState(true, true, "RUNNING")); !resp.Diagnostics.HasError() {
		t.Error("expected error")
	}
}

func TestServiceResource_Delete_LeavesService(t *testing.T) {
	f := stoppedNFS()
	if resp := doDelete(t, serviceResource(f), serviceState(true, true, "RUNNING")); resp.Diagnostics.HasError() || len(f.calls) != 0 {
		t.Errorf("expected no calls, got %v %v", f.calls, resp.Diagnostics)
	}
}

func TestServiceResource_ImportState(t *testing.T) {
	resp := doImport(t, serviceResource(stoppedNFS()), "nfs")
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	s := getState[ServiceResourceModel](t, resp.State)
	if s.ID.ValueString() != "nfs" || s.Service.ValueString() != "nfs" {
		t.Errorf("unexpected import state %+v", s)
	}
}
