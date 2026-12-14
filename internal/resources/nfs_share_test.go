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

func testNFSShare() *truenas.NFSShare {
	return &truenas.NFSShare{
		ID: 3, Path: "/mnt/nas/photos", Comment: "", Networks: []string{"192.168.1.0/24"}, Hosts: []string{},
		ReadOnly: true, MapallUser: "brian", MapallGroup: "dialout", Security: []string{}, Enabled: true,
	}
}

func nfsShareModel(id string) NFSShareResourceModel {
	m := NFSShareResourceModel{
		ID:              types.StringNull(),
		Path:            types.StringValue("/mnt/nas/photos"),
		Comment:         types.StringValue(""),
		Networks:        stringsToSet([]string{"192.168.1.0/24"}),
		Hosts:           stringsToSet(nil),
		ReadOnly:        types.BoolValue(true),
		MaprootUser:     types.StringNull(),
		MaprootGroup:    types.StringNull(),
		MapallUser:      types.StringValue("brian"),
		MapallGroup:     types.StringValue("dialout"),
		Security:        stringsToSet(nil),
		Enabled:         types.BoolValue(true),
		ExposeSnapshots: types.BoolValue(false),
	}
	if id != "" {
		m.ID = types.StringValue(id)
	}
	return m
}

func nfsShareResource(svc *truenas.MockNFSService) *NFSShareResource {
	return &NFSShareResource{BaseResource: BaseResource{services: &services.TrueNASServices{NFS: svc}}}
}

func TestNFSShareResource_Basics(t *testing.T) {
	testMetadata(t, NewNFSShareResource(), "truenas_nfs_share")
	testConfigure(t, NewNFSShareResource)
	resourceSchemaOf(t, NewNFSShareResource())
}

func TestNFSShareResource_Create(t *testing.T) {
	var got truenas.CreateNFSShareOpts
	r := nfsShareResource(&truenas.MockNFSService{
		CreateShareFunc: func(ctx context.Context, opts truenas.CreateNFSShareOpts) (*truenas.NFSShare, error) {
			got = opts
			return testNFSShare(), nil
		},
	})
	resp := doCreate(t, r, nfsShareModel(""))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	want := truenas.CreateNFSShareOpts{
		Path: "/mnt/nas/photos", Networks: []string{"192.168.1.0/24"}, Hosts: []string{}, ReadOnly: true,
		MapallUser: "brian", MapallGroup: "dialout", Security: []string{}, Enabled: true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected %+v, got %+v", want, got)
	}
	state := getState[NFSShareResourceModel](t, resp.State)
	if state.ID.ValueString() != "3" || !state.MaprootUser.IsNull() || state.MapallUser.ValueString() != "brian" {
		t.Errorf("unexpected state %+v", state)
	}
}

func TestNFSShareResource_Create_Errors(t *testing.T) {
	for name, fn := range map[string]func(ctx context.Context, opts truenas.CreateNFSShareOpts) (*truenas.NFSShare, error){
		"api error": func(ctx context.Context, opts truenas.CreateNFSShareOpts) (*truenas.NFSShare, error) {
			return nil, errors.New("boom")
		},
		"nil": func(ctx context.Context, opts truenas.CreateNFSShareOpts) (*truenas.NFSShare, error) { return nil, nil },
	} {
		t.Run(name, func(t *testing.T) {
			if resp := doCreate(t, nfsShareResource(&truenas.MockNFSService{CreateShareFunc: fn}), nfsShareModel("")); !resp.Diagnostics.HasError() {
				t.Fatal("expected error")
			}
		})
	}
}

func TestNFSShareResource_Read(t *testing.T) {
	r := nfsShareResource(&truenas.MockNFSService{
		GetShareFunc: func(ctx context.Context, id int64) (*truenas.NFSShare, error) {
			s := testNFSShare()
			s.Hosts = []string{"192.168.1.100"}
			return s, nil
		},
	})
	resp := doRead(t, r, nfsShareModel("3"))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if hosts := setToStrings(getState[NFSShareResourceModel](t, resp.State).Hosts); !reflect.DeepEqual(hosts, []string{"192.168.1.100"}) {
		t.Errorf("expected hosts drift read, got %v", hosts)
	}
}

func TestNFSShareResource_Read_GoneAndErrors(t *testing.T) {
	if resp := doRead(t, nfsShareResource(&truenas.MockNFSService{}), nfsShareModel("3")); resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Error("expected resource removed when share is gone")
	}
	r := nfsShareResource(&truenas.MockNFSService{
		GetShareFunc: func(ctx context.Context, id int64) (*truenas.NFSShare, error) { return nil, errors.New("boom") },
	})
	if resp := doRead(t, r, nfsShareModel("3")); !resp.Diagnostics.HasError() {
		t.Error("expected API error")
	}
	if resp := doRead(t, r, nfsShareModel("x")); !resp.Diagnostics.HasError() {
		t.Error("expected invalid ID error")
	}
}

func TestNFSShareResource_Update(t *testing.T) {
	var gotID int64
	var got truenas.UpdateNFSShareOpts
	r := nfsShareResource(&truenas.MockNFSService{
		UpdateShareFunc: func(ctx context.Context, id int64, opts truenas.UpdateNFSShareOpts) (*truenas.NFSShare, error) {
			gotID, got = id, opts
			s := testNFSShare()
			s.ReadOnly = false
			return s, nil
		},
	})
	plan := nfsShareModel("3")
	plan.ReadOnly = types.BoolValue(false)
	resp := doUpdate(t, r, nfsShareModel("3"), plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if gotID != 3 || got.ReadOnly {
		t.Errorf("unexpected update id=%d opts=%+v", gotID, got)
	}
	if getState[NFSShareResourceModel](t, resp.State).ReadOnly.ValueBool() {
		t.Error("expected read_only false in state")
	}
}

func TestNFSShareResource_Update_Errors(t *testing.T) {
	for name, fn := range map[string]func(ctx context.Context, id int64, opts truenas.UpdateNFSShareOpts) (*truenas.NFSShare, error){
		"api error": func(ctx context.Context, id int64, opts truenas.UpdateNFSShareOpts) (*truenas.NFSShare, error) {
			return nil, errors.New("boom")
		},
		"nil": func(ctx context.Context, id int64, opts truenas.UpdateNFSShareOpts) (*truenas.NFSShare, error) {
			return nil, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			if resp := doUpdate(t, nfsShareResource(&truenas.MockNFSService{UpdateShareFunc: fn}), nfsShareModel("3"), nfsShareModel("3")); !resp.Diagnostics.HasError() {
				t.Fatal("expected error")
			}
		})
	}
	if resp := doUpdate(t, nfsShareResource(&truenas.MockNFSService{}), nfsShareModel("x"), nfsShareModel("x")); !resp.Diagnostics.HasError() {
		t.Error("expected invalid ID error")
	}
}

func TestNFSShareResource_Delete(t *testing.T) {
	var gotID int64
	r := nfsShareResource(&truenas.MockNFSService{
		DeleteShareFunc: func(ctx context.Context, id int64) error {
			gotID = id
			return nil
		},
	})
	if resp := doDelete(t, r, nfsShareModel("3")); resp.Diagnostics.HasError() || gotID != 3 {
		t.Fatalf("unexpected result: %v id=%d", resp.Diagnostics, gotID)
	}
	r = nfsShareResource(&truenas.MockNFSService{
		DeleteShareFunc: func(ctx context.Context, id int64) error { return errors.New("boom") },
	})
	if resp := doDelete(t, r, nfsShareModel("3")); !resp.Diagnostics.HasError() {
		t.Error("expected API error")
	}
	if resp := doDelete(t, r, nfsShareModel("x")); !resp.Diagnostics.HasError() {
		t.Error("expected invalid ID error")
	}
}

func TestNFSShareResource_ImportState(t *testing.T) {
	shares := []truenas.NFSShare{
		{ID: 3, Path: "/mnt/nas/photos"},
		{ID: 4, Path: "/mnt/nas/dvr"},
		{ID: 5, Path: "/mnt/nas/dup"},
		{ID: 6, Path: "/mnt/nas/dup"},
	}
	r := nfsShareResource(&truenas.MockNFSService{
		ListSharesFunc: func(ctx context.Context) ([]truenas.NFSShare, error) { return shares, nil },
	})
	tests := []struct {
		id      string
		wantID  string
		wantErr bool
	}{
		{"3", "3", false},
		{"/mnt/nas/dvr", "4", false},
		{"/mnt/nas/missing", "", true},
		{"/mnt/nas/dup", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			resp := doImport(t, r, tt.id)
			if resp.Diagnostics.HasError() != tt.wantErr {
				t.Fatalf("wantErr=%v, got %v", tt.wantErr, resp.Diagnostics)
			}
			if !tt.wantErr {
				if got := getState[NFSShareResourceModel](t, resp.State).ID.ValueString(); got != tt.wantID {
					t.Errorf("expected id %q, got %q", tt.wantID, got)
				}
			}
		})
	}

	r = nfsShareResource(&truenas.MockNFSService{
		ListSharesFunc: func(ctx context.Context) ([]truenas.NFSShare, error) { return nil, errors.New("boom") },
	})
	if resp := doImport(t, r, "/mnt/nas/dvr"); !resp.Diagnostics.HasError() {
		t.Error("expected list error")
	}
}
