package generated

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"libvirt.org/go/libvirtxml"
)

func assertAllComputed(t *testing.T, prefix string, attrs map[string]schema.Attribute) {
	t.Helper()
	for name, attr := range attrs {
		p := prefix + name
		if !attr.IsComputed() || attr.IsOptional() || attr.IsRequired() {
			t.Errorf("%s: expected computed-only attribute (computed=%t optional=%t required=%t)",
				p, attr.IsComputed(), attr.IsOptional(), attr.IsRequired())
		}
		switch a := attr.(type) {
		case schema.SingleNestedAttribute:
			assertAllComputed(t, p+".", a.Attributes)
		case schema.ListNestedAttribute:
			assertAllComputed(t, p+"[].", a.NestedObject.Attributes)
		}
	}
}

func TestDataSourceSchemasAreComputedOnly(t *testing.T) {
	tests := map[string]schema.Schema{
		"domain":         DomainDataSourceSchema(nil),
		"network":        NetworkDataSourceSchema(nil),
		"storage_pool":   StoragePoolDataSourceSchema(nil),
		"storage_volume": StorageVolumeDataSourceSchema(nil),
	}
	for name, s := range tests {
		t.Run(name, func(t *testing.T) {
			if diags := s.ValidateImplementation(context.Background()); diags.HasError() {
				t.Fatalf("invalid schema implementation: %v", diags)
			}
			assertAllComputed(t, "", s.Attributes)
		})
	}
}

func TestDataSourceSchemaTypesMatchModels(t *testing.T) {
	cases := []struct {
		name   string
		schema schema.Schema
		want   types.ObjectType
	}{
		{"domain", DomainDataSourceSchema(nil), types.ObjectType{AttrTypes: DomainAttributeTypes()}},
		{"network", NetworkDataSourceSchema(nil), types.ObjectType{AttrTypes: NetworkAttributeTypes()}},
		{"storage_pool", StoragePoolDataSourceSchema(nil), types.ObjectType{AttrTypes: StoragePoolAttributeTypes()}},
		{"storage_volume", StorageVolumeDataSourceSchema(nil), types.ObjectType{AttrTypes: StorageVolumeAttributeTypes()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.schema.Type(); !got.Equal(tc.want) {
				t.Fatalf("data source schema type does not match model attribute types\n got: %s\nwant: %s", got, tc.want)
			}
		})
	}
}

func TestDomainFromXMLWithoutPlanPopulatesDataSourceState(t *testing.T) {
	ctx := context.Background()

	xml := &libvirtxml.Domain{
		Type:   "kvm",
		Name:   "test-datasource",
		UUID:   "8f6b1c1e-3a52-4c3e-9a3d-0d2b6f7c1a11",
		Memory: &libvirtxml.DomainMemory{Value: 524288, Unit: "KiB"},
		VCPU:   &libvirtxml.DomainVCPU{Value: 2, Placement: "static"},
		CPU:    &libvirtxml.DomainCPU{Mode: "host-passthrough"},
		OS: &libvirtxml.DomainOS{
			Type: &libvirtxml.DomainOSType{Arch: "x86_64", Machine: "pc-q35-10.1", Type: "hvm"},
		},
		Devices: &libvirtxml.DomainDeviceList{
			Disks: []libvirtxml.DomainDisk{
				{
					Device: "disk",
					Source: &libvirtxml.DomainDiskSource{File: &libvirtxml.DomainDiskSourceFile{File: "/var/lib/libvirt/images/a.qcow2"}},
					Target: &libvirtxml.DomainDiskTarget{Dev: "vda", Bus: "virtio"},
				},
				{
					Device: "cdrom",
					Target: &libvirtxml.DomainDiskTarget{Dev: "sda", Bus: "sata"},
				},
			},
			Interfaces: []libvirtxml.DomainInterface{
				{
					MAC:    &libvirtxml.DomainInterfaceMAC{Address: "52:54:00:12:34:56"},
					Source: &libvirtxml.DomainInterfaceSource{Network: &libvirtxml.DomainInterfaceSourceNetwork{Network: "default"}},
					Target: &libvirtxml.DomainInterfaceTarget{Dev: "vnet0"},
				},
			},
			Graphics: []libvirtxml.DomainGraphic{
				{VNC: &libvirtxml.DomainGraphicVNC{Port: 5900}},
			},
		},
	}

	model, err := DomainFromXML(ctx, xml, nil)
	if err != nil {
		t.Fatalf("DomainFromXML failed: %v", err)
	}

	if model.Memory.ValueInt64() != 524288 || model.MemoryUnit.ValueString() != "KiB" {
		t.Errorf("unexpected memory: %v %v", model.Memory, model.MemoryUnit)
	}
	if model.UUID.ValueString() != xml.UUID {
		t.Errorf("unexpected uuid: %v", model.UUID)
	}

	var cpu DomainCPUModel
	if diags := model.CPU.As(ctx, &cpu, basetypes.ObjectAsOptions{}); diags.HasError() {
		t.Fatalf("reading cpu: %v", diags)
	}
	if cpu.Mode.ValueString() != "host-passthrough" {
		t.Errorf("expected cpu.mode from XML without a plan, got %v", cpu.Mode)
	}

	var devices DomainDeviceListModel
	if diags := model.Devices.As(ctx, &devices, basetypes.ObjectAsOptions{}); diags.HasError() {
		t.Fatalf("reading devices: %v", diags)
	}

	var disks []DomainDiskModel
	if diags := devices.Disks.ElementsAs(ctx, &disks, false); diags.HasError() {
		t.Fatalf("reading disks: %v", diags)
	}
	if len(disks) != 2 {
		t.Fatalf("expected 2 disks, got %d", len(disks))
	}
	for i, dev := range []string{"vda", "sda"} {
		var target DomainDiskTargetModel
		if diags := disks[i].Target.As(ctx, &target, basetypes.ObjectAsOptions{}); diags.HasError() {
			t.Fatalf("reading disk %d target: %v", i, diags)
		}
		if target.Dev.ValueString() != dev {
			t.Errorf("disk %d: expected target.dev %q, got %v", i, dev, target.Dev)
		}
	}

	var ifaces []DomainInterfaceModel
	if diags := devices.Interfaces.ElementsAs(ctx, &ifaces, false); diags.HasError() {
		t.Fatalf("reading interfaces: %v", diags)
	}
	if len(ifaces) != 1 {
		t.Fatalf("expected 1 interface, got %d", len(ifaces))
	}
	var ifaceTarget DomainInterfaceTargetModel
	if diags := ifaces[0].Target.As(ctx, &ifaceTarget, basetypes.ObjectAsOptions{}); diags.HasError() {
		t.Fatalf("reading interface target: %v", diags)
	}
	if ifaceTarget.Dev.ValueString() != "vnet0" {
		t.Errorf("expected interface target.dev from XML without a plan, got %v", ifaceTarget.Dev)
	}

	var graphics []DomainGraphicModel
	if diags := devices.Graphics.ElementsAs(ctx, &graphics, false); diags.HasError() {
		t.Fatalf("reading graphics: %v", diags)
	}
	if len(graphics) != 1 {
		t.Fatalf("expected 1 graphics device, got %d", len(graphics))
	}
	var vnc DomainGraphicVNCModel
	if diags := graphics[0].VNC.As(ctx, &vnc, basetypes.ObjectAsOptions{}); diags.HasError() {
		t.Fatalf("reading vnc: %v", diags)
	}
	if !vnc.Passwd.IsNull() {
		t.Errorf("expected vnc.passwd to be null when absent from XML, got %v", vnc.Passwd)
	}

	// The model must be storable in state using the generated data source schema.
	s := DomainDataSourceSchema(nil)
	state := tfsdk.State{
		Schema: s,
		Raw:    tftypes.NewValue(s.Type().TerraformType(ctx), nil),
	}
	if diags := state.Set(ctx, model); diags.HasError() {
		t.Fatalf("setting state from model: %v", diags)
	}
}
