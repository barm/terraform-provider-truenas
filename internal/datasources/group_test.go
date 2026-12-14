package datasources

import (
	"context"
	"errors"
	"testing"

	"github.com/deevus/terraform-provider-truenas/internal/services"
	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func groupDataSourceSchema(t *testing.T) datasource.SchemaResponse {
	t.Helper()
	resp := datasource.SchemaResponse{}
	NewGroupDataSource().Schema(context.Background(), datasource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", resp.Diagnostics)
	}
	return resp
}

func readGroupDataSource(t *testing.T, svc *truenas.MockGroupService, name types.String, gid types.Int64) (*datasource.ReadResponse, GroupDataSourceModel) {
	t.Helper()
	ctx := context.Background()
	s := groupDataSourceSchema(t).Schema
	nullRaw := tftypes.NewValue(s.Type().TerraformType(ctx), nil)

	cfg := tfsdk.State{Schema: s, Raw: nullRaw}
	model := GroupDataSourceModel{
		ID: types.StringNull(), GID: gid, Name: name, Builtin: types.BoolNull(), SMB: types.BoolNull(),
		Users: types.SetNull(types.Int64Type),
	}
	if diags := cfg.Set(ctx, &model); diags.HasError() {
		t.Fatalf("config: %v", diags)
	}

	d := &GroupDataSource{services: &services.TrueNASServices{Group: svc}}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s, Raw: nullRaw}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: cfg.Raw}}, resp)

	var out GroupDataSourceModel
	if !resp.Diagnostics.HasError() {
		resp.State.Get(ctx, &out)
	}
	return resp, out
}

func TestGroupDataSource_Metadata(t *testing.T) {
	resp := &datasource.MetadataResponse{}
	NewGroupDataSource().Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "truenas"}, resp)
	if resp.TypeName != "truenas_group" {
		t.Errorf("expected truenas_group, got %q", resp.TypeName)
	}
}

func TestGroupDataSource_SchemaAndValidators(t *testing.T) {
	s := groupDataSourceSchema(t).Schema
	for _, a := range []string{"id", "gid", "name", "builtin", "smb", "users"} {
		if _, ok := s.Attributes[a]; !ok {
			t.Errorf("missing attribute %q", a)
		}
	}
	if v := NewGroupDataSource().(*GroupDataSource).ConfigValidators(context.Background()); len(v) != 1 {
		t.Errorf("expected one config validator, got %d", len(v))
	}
}

func TestGroupDataSource_Configure(t *testing.T) {
	tests := []struct {
		name    string
		data    any
		wantErr bool
	}{
		{"services", &services.TrueNASServices{}, false},
		{"nil", nil, false},
		{"wrong type", 42, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := NewGroupDataSource().(*GroupDataSource)
			resp := &datasource.ConfigureResponse{}
			d.Configure(context.Background(), datasource.ConfigureRequest{ProviderData: tt.data}, resp)
			if resp.Diagnostics.HasError() != tt.wantErr {
				t.Errorf("wantErr=%v, got %v", tt.wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestGroupDataSource_Read(t *testing.T) {
	dialout := &truenas.Group{ID: 41, GID: 20, Name: "dialout", Builtin: true, Users: []int64{70}}
	svc := &truenas.MockGroupService{
		GetByNameFunc: func(ctx context.Context, name string) (*truenas.Group, error) {
			switch name {
			case "dialout":
				return dialout, nil
			case "broken":
				return nil, errors.New("boom")
			}
			return nil, nil
		},
		GetByGIDFunc: func(ctx context.Context, gid int64) (*truenas.Group, error) {
			if gid == 20 {
				return dialout, nil
			}
			return nil, nil
		},
	}

	_, byName := readGroupDataSource(t, svc, types.StringValue("dialout"), types.Int64Null())
	if byName.ID.ValueString() != "41" || byName.GID.ValueInt64() != 20 || !byName.Builtin.ValueBool() || byName.Users.IsNull() {
		t.Errorf("unexpected lookup by name: %+v", byName)
	}

	svc.GetByGIDFunc = func(ctx context.Context, gid int64) (*truenas.Group, error) {
		if gid == 20 {
			return &truenas.Group{ID: 41, GID: 20, Name: "dialout", Builtin: true}, nil
		}
		return nil, nil
	}
	_, byGID := readGroupDataSource(t, svc, types.StringNull(), types.Int64Value(20))
	if byGID.Name.ValueString() != "dialout" {
		t.Errorf("unexpected lookup by GID: %+v", byGID)
	}

	if resp, _ := readGroupDataSource(t, svc, types.StringValue("missing"), types.Int64Null()); !resp.Diagnostics.HasError() {
		t.Error("expected not found error")
	}
	if resp, _ := readGroupDataSource(t, svc, types.StringValue("broken"), types.Int64Null()); !resp.Diagnostics.HasError() {
		t.Error("expected API error")
	}
}

func TestGroupDataSource_Read_MalformedConfig(t *testing.T) {
	ctx := context.Background()
	s := groupDataSourceSchema(t).Schema
	d := &GroupDataSource{services: &services.TrueNASServices{Group: &truenas.MockGroupService{}}}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: tftypes.NewValue(tftypes.String, "bad")}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Error("expected error for malformed config")
	}
}
