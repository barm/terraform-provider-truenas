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

func testNFSConfig() *truenas.NFSConfig {
	return &truenas.NFSConfig{
		AllowNonroot: true, Protocols: []string{"NFSV3", "NFSV4"}, Bindip: []string{}, ManagedNfsd: true,
	}
}

// nfsConfigPlan sets allow_nonroot and protocols and leaves the rest unknown,
// as Terraform plans a first create with only those configured.
func nfsConfigPlan() NFSConfigResourceModel {
	return NFSConfigResourceModel{
		ID:              types.StringUnknown(),
		Servers:         types.Int64Unknown(),
		AllowNonroot:    types.BoolValue(true),
		Protocols:       stringsToSet([]string{"NFSV3", "NFSV4"}),
		V4Krb:           types.BoolUnknown(),
		V4Domain:        types.StringUnknown(),
		Bindip:          types.SetUnknown(types.StringType),
		MountdPort:      types.Int64Unknown(),
		RpcstatdPort:    types.Int64Unknown(),
		RpclockdPort:    types.Int64Unknown(),
		MountdLog:       types.BoolUnknown(),
		StatdLockdLog:   types.BoolUnknown(),
		UserdManageGids: types.BoolUnknown(),
		RDMA:            types.BoolUnknown(),
		ManagedNfsd:     types.BoolUnknown(),
	}
}

func nfsConfigState() NFSConfigResourceModel {
	var m NFSConfigResourceModel
	mapNFSConfigToModel(testNFSConfig(), &m)
	return m
}

func nfsConfigResource(svc *truenas.MockNFSService) *NFSConfigResource {
	return &NFSConfigResource{BaseResource: BaseResource{services: &services.TrueNASServices{NFS: svc}}}
}

func TestNFSConfigResource_Basics(t *testing.T) {
	testMetadata(t, NewNFSConfigResource(), "truenas_nfs_config")
	testConfigure(t, NewNFSConfigResource)
	resourceSchemaOf(t, NewNFSConfigResource())
}

func TestNFSConfigResource_Create_SendsOnlyKnown(t *testing.T) {
	var got truenas.UpdateNFSConfigOpts
	r := nfsConfigResource(&truenas.MockNFSService{
		UpdateConfigFunc: func(ctx context.Context, opts truenas.UpdateNFSConfigOpts) (*truenas.NFSConfig, error) {
			got = opts
			return testNFSConfig(), nil
		},
	})
	resp := doCreate(t, r, nfsConfigPlan())
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	want := truenas.UpdateNFSConfigOpts{AllowNonroot: truenas.BoolPtr(true), Protocols: []string{"NFSV3", "NFSV4"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected %+v, got %+v", want, got)
	}
	state := getState[NFSConfigResourceModel](t, resp.State)
	if state.ID.ValueString() != "nfs_config" || state.Servers.ValueInt64() != 0 || !state.ManagedNfsd.ValueBool() {
		t.Errorf("unexpected state %+v", state)
	}
}

func TestNFSConfigResource_Create_Errors(t *testing.T) {
	for name, fn := range map[string]func(ctx context.Context, opts truenas.UpdateNFSConfigOpts) (*truenas.NFSConfig, error){
		"api error": func(ctx context.Context, opts truenas.UpdateNFSConfigOpts) (*truenas.NFSConfig, error) {
			return nil, errors.New("boom")
		},
		"nil": func(ctx context.Context, opts truenas.UpdateNFSConfigOpts) (*truenas.NFSConfig, error) {
			return nil, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			if resp := doCreate(t, nfsConfigResource(&truenas.MockNFSService{UpdateConfigFunc: fn}), nfsConfigPlan()); !resp.Diagnostics.HasError() {
				t.Fatal("expected error")
			}
		})
	}
}

func TestNFSConfigResource_Read(t *testing.T) {
	r := nfsConfigResource(&truenas.MockNFSService{
		GetConfigFunc: func(ctx context.Context) (*truenas.NFSConfig, error) {
			c := testNFSConfig()
			c.AllowNonroot = false
			return c, nil
		},
	})
	resp := doRead(t, r, nfsConfigState())
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if getState[NFSConfigResourceModel](t, resp.State).AllowNonroot.ValueBool() {
		t.Error("expected drift read")
	}

	for name, fn := range map[string]func(ctx context.Context) (*truenas.NFSConfig, error){
		"api error": func(ctx context.Context) (*truenas.NFSConfig, error) { return nil, errors.New("boom") },
		"nil":       func(ctx context.Context) (*truenas.NFSConfig, error) { return nil, nil },
	} {
		t.Run(name, func(t *testing.T) {
			if resp := doRead(t, nfsConfigResource(&truenas.MockNFSService{GetConfigFunc: fn}), nfsConfigState()); !resp.Diagnostics.HasError() {
				t.Fatal("expected error")
			}
		})
	}
}

func TestNFSConfigResource_Update(t *testing.T) {
	var got truenas.UpdateNFSConfigOpts
	r := nfsConfigResource(&truenas.MockNFSService{
		UpdateConfigFunc: func(ctx context.Context, opts truenas.UpdateNFSConfigOpts) (*truenas.NFSConfig, error) {
			got = opts
			c := testNFSConfig()
			c.Servers, c.ManagedNfsd = 8, false
			return c, nil
		},
	})
	plan := nfsConfigState()
	plan.Servers = types.Int64Value(8)
	plan.ManagedNfsd = types.BoolUnknown()
	resp := doUpdate(t, r, nfsConfigState(), plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if got.Servers == nil || *got.Servers != 8 || got.V4Domain == nil || got.MountdPort == nil {
		t.Errorf("expected known values sent, got %+v", got)
	}
	if s := getState[NFSConfigResourceModel](t, resp.State); s.Servers.ValueInt64() != 8 || s.ManagedNfsd.ValueBool() {
		t.Errorf("unexpected state %+v", s)
	}

	r = nfsConfigResource(&truenas.MockNFSService{
		UpdateConfigFunc: func(ctx context.Context, opts truenas.UpdateNFSConfigOpts) (*truenas.NFSConfig, error) {
			return nil, errors.New("boom")
		},
	})
	if resp := doUpdate(t, r, nfsConfigState(), plan); !resp.Diagnostics.HasError() {
		t.Error("expected API error")
	}
}

func TestNFSConfigResource_Delete_LeavesServer(t *testing.T) {
	called := false
	r := nfsConfigResource(&truenas.MockNFSService{
		UpdateConfigFunc: func(ctx context.Context, opts truenas.UpdateNFSConfigOpts) (*truenas.NFSConfig, error) {
			called = true
			return nil, nil
		},
	})
	if resp := doDelete(t, r, nfsConfigState()); resp.Diagnostics.HasError() || called {
		t.Errorf("expected no API call and no error, got called=%v %v", called, resp.Diagnostics)
	}
}

func TestNFSConfigResource_ImportState(t *testing.T) {
	r := nfsConfigResource(&truenas.MockNFSService{})
	if resp := doImport(t, r, "nfs_config"); resp.Diagnostics.HasError() {
		t.Errorf("unexpected errors: %v", resp.Diagnostics)
	}
	if resp := doImport(t, r, "nfs"); !resp.Diagnostics.HasError() {
		t.Error("expected error for wrong import ID")
	}
}
