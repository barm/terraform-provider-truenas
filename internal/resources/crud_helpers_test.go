package resources

import (
	"context"
	"testing"

	"github.com/deevus/terraform-provider-truenas/internal/services"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// These helpers drive a resource's CRUD methods from typed models, so tests
// do not have to hand-build tftypes values.

func resourceSchemaOf(t *testing.T, r resource.Resource) schema.Schema {
	t.Helper()
	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", resp.Diagnostics)
	}
	if diags := resp.Schema.ValidateImplementation(context.Background()); diags.HasError() {
		t.Fatalf("invalid schema: %v", diags)
	}
	return resp.Schema
}

func nullRaw(s schema.Schema) tftypes.Value {
	return tftypes.NewValue(s.Type().TerraformType(context.Background()), nil)
}

func stateFromModel(t *testing.T, s schema.Schema, model any) tfsdk.State {
	t.Helper()
	st := tfsdk.State{Schema: s, Raw: nullRaw(s)}
	if diags := st.Set(context.Background(), model); diags.HasError() {
		t.Fatalf("building state: %v", diags)
	}
	return st
}

func planFromModel(t *testing.T, s schema.Schema, model any) tfsdk.Plan {
	t.Helper()
	st := stateFromModel(t, s, model)
	return tfsdk.Plan{Schema: s, Raw: st.Raw}
}

func configFromModel(t *testing.T, s schema.Schema, model any) tfsdk.Config {
	t.Helper()
	st := stateFromModel(t, s, model)
	return tfsdk.Config{Schema: s, Raw: st.Raw}
}

func doCreate(t *testing.T, r resource.Resource, plan any) *resource.CreateResponse {
	t.Helper()
	s := resourceSchemaOf(t, r)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: nullRaw(s)}}
	r.Create(context.Background(), resource.CreateRequest{Plan: planFromModel(t, s, plan)}, resp)
	return resp
}

func doRead(t *testing.T, r resource.Resource, state any) *resource.ReadResponse {
	t.Helper()
	s := resourceSchemaOf(t, r)
	st := stateFromModel(t, s, state)
	resp := &resource.ReadResponse{State: st}
	r.Read(context.Background(), resource.ReadRequest{State: st}, resp)
	return resp
}

func doUpdate(t *testing.T, r resource.Resource, state, plan any) *resource.UpdateResponse {
	t.Helper()
	s := resourceSchemaOf(t, r)
	st := stateFromModel(t, s, state)
	resp := &resource.UpdateResponse{State: st}
	r.Update(context.Background(), resource.UpdateRequest{State: st, Plan: planFromModel(t, s, plan)}, resp)
	return resp
}

func doDelete(t *testing.T, r resource.Resource, state any) *resource.DeleteResponse {
	t.Helper()
	s := resourceSchemaOf(t, r)
	st := stateFromModel(t, s, state)
	resp := &resource.DeleteResponse{State: st}
	r.Delete(context.Background(), resource.DeleteRequest{State: st}, resp)
	return resp
}

func doImport(t *testing.T, r resource.ResourceWithImportState, id string) *resource.ImportStateResponse {
	t.Helper()
	s := resourceSchemaOf(t, r)
	resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: nullRaw(s)}}
	r.ImportState(context.Background(), resource.ImportStateRequest{ID: id}, resp)
	return resp
}

func doValidateConfig(t *testing.T, r resource.ResourceWithValidateConfig, config any) diag.Diagnostics {
	t.Helper()
	s := resourceSchemaOf(t, r)
	resp := &resource.ValidateConfigResponse{}
	r.ValidateConfig(context.Background(), resource.ValidateConfigRequest{Config: configFromModel(t, s, config)}, resp)
	return resp.Diagnostics
}

// getState decodes a response state into a model, failing the test on error.
func getState[T any](t *testing.T, st tfsdk.State) T {
	t.Helper()
	var out T
	if diags := st.Get(context.Background(), &out); diags.HasError() {
		t.Fatalf("reading state: %v", diags)
	}
	return out
}

// testConfigure runs the shared Configure checks for a resource.
func testConfigure(t *testing.T, newResource func() resource.Resource) {
	t.Helper()
	tests := []struct {
		name    string
		data    any
		wantErr bool
	}{
		{"services", &services.TrueNASServices{}, false},
		{"nil", nil, false},
		{"wrong type", "not services", true},
	}
	for _, tt := range tests {
		t.Run("Configure/"+tt.name, func(t *testing.T) {
			r := newResource().(resource.ResourceWithConfigure)
			resp := &resource.ConfigureResponse{}
			r.Configure(context.Background(), resource.ConfigureRequest{ProviderData: tt.data}, resp)
			if resp.Diagnostics.HasError() != tt.wantErr {
				t.Errorf("wantErr=%v, got %v", tt.wantErr, resp.Diagnostics)
			}
		})
	}
}

// testMetadata checks a resource's type name.
func testMetadata(t *testing.T, r resource.Resource, want string) {
	t.Helper()
	resp := &resource.MetadataResponse{}
	r.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: "truenas"}, resp)
	if resp.TypeName != want {
		t.Errorf("expected type name %q, got %q", want, resp.TypeName)
	}
}

// TestNewResources_MalformedData checks that every CRUD method of the
// resources added alongside these helpers reports, rather than panics on,
// plan/state/config data it cannot decode.
func TestNewResources_MalformedData(t *testing.T) {
	ctx := context.Background()
	bad := tftypes.NewValue(tftypes.String, "not an object")
	for name, newResource := range map[string]func() resource.Resource{
		"group":                  NewGroupResource,
		"user":                   NewUserResource,
		"nfs_share":              NewNFSShareResource,
		"nfs_config":             NewNFSConfigResource,
		"service":                NewServiceResource,
		"periodic_snapshot_task": NewPeriodicSnapshotTaskResource,
	} {
		t.Run(name, func(t *testing.T) {
			r := newResource()
			s := resourceSchemaOf(t, r)
			badPlan := tfsdk.Plan{Schema: s, Raw: bad}
			badState := tfsdk.State{Schema: s, Raw: bad}

			createResp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: nullRaw(s)}}
			r.Create(ctx, resource.CreateRequest{Plan: badPlan}, createResp)
			readResp := &resource.ReadResponse{State: badState}
			r.Read(ctx, resource.ReadRequest{State: badState}, readResp)
			updateResp := &resource.UpdateResponse{State: badState}
			r.Update(ctx, resource.UpdateRequest{Plan: badPlan, State: badState}, updateResp)

			for op, d := range map[string]diag.Diagnostics{
				"create": createResp.Diagnostics, "read": readResp.Diagnostics, "update": updateResp.Diagnostics,
			} {
				if !d.HasError() {
					t.Errorf("%s: expected error", op)
				}
			}

			// Singletons ignore state on delete, so only check the others.
			deleteResp := &resource.DeleteResponse{State: badState}
			r.Delete(ctx, resource.DeleteRequest{State: badState}, deleteResp)
			if name != "nfs_config" && name != "service" && !deleteResp.Diagnostics.HasError() {
				t.Error("delete: expected error")
			}

			if v, ok := r.(resource.ResourceWithValidateConfig); ok {
				resp := &resource.ValidateConfigResponse{}
				v.ValidateConfig(ctx, resource.ValidateConfigRequest{Config: tfsdk.Config{Schema: s, Raw: bad}}, resp)
				if !resp.Diagnostics.HasError() {
					t.Error("validate: expected error")
				}
			}
		})
	}
}
