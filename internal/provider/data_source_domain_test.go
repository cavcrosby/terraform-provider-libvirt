package provider

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestDomainDataSourceSchema(t *testing.T) {
	ctx := context.Background()
	d := &DomainDataSource{}
	resp := &datasource.SchemaResponse{}

	d.Schema(ctx, datasource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	if diags := resp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("invalid schema implementation: %v", diags)
	}

	for _, name := range []string{"name", "uuid", "inactive"} {
		attr, ok := resp.Schema.Attributes[name]
		if !ok {
			t.Fatalf("expected %q attribute", name)
		}
		if !attr.IsOptional() || attr.IsRequired() {
			t.Errorf("%q: expected optional lookup argument", name)
		}
	}

	for _, name := range []string{"devices", "memory", "os", "cpu"} {
		attr, ok := resp.Schema.Attributes[name]
		if !ok {
			t.Fatalf("expected %q attribute", name)
		}
		if !attr.IsComputed() || attr.IsOptional() {
			t.Errorf("%q: expected computed-only attribute", name)
		}
	}

	if _, ok := resp.Schema.Attributes["running"]; ok {
		t.Error("data source must only expose libvirt XML attributes")
	}
}

func TestAccDomainDataSource_basic(t *testing.T) {
	name := "test-domain-datasource"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckDomainDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccDomainDataSourceConfig(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					// Lookup by name
					resource.TestCheckResourceAttr("data.libvirt_domain.by_name", "name", name),
					resource.TestCheckResourceAttrPair("data.libvirt_domain.by_name", "uuid", "libvirt_domain.test", "uuid"),
					resource.TestCheckResourceAttr("data.libvirt_domain.by_name", "type", "kvm"),
					resource.TestCheckResourceAttr("data.libvirt_domain.by_name", "memory", "524288"),
					resource.TestCheckResourceAttr("data.libvirt_domain.by_name", "memory_unit", "KiB"),
					resource.TestCheckResourceAttr("data.libvirt_domain.by_name", "vcpu", "1"),
					resource.TestCheckResourceAttr("data.libvirt_domain.by_name", "os.type", "hvm"),
					resource.TestCheckResourceAttrSet("data.libvirt_domain.by_name", "os.type_machine"),
					resource.TestCheckResourceAttr("data.libvirt_domain.by_name", "devices.interfaces.#", "1"),
					resource.TestCheckResourceAttr("data.libvirt_domain.by_name", "devices.interfaces.0.source.network.network", "default"),
					resource.TestCheckResourceAttrSet("data.libvirt_domain.by_name", "devices.interfaces.0.mac.address"),
					resource.TestCheckResourceAttr("data.libvirt_domain.by_name", "devices.graphics.#", "1"),
					// Secure XML is never requested, so the VNC password must not be in state
					resource.TestCheckNoResourceAttr("data.libvirt_domain.by_name", "devices.graphics.0.vnc.passwd"),

					// Lookup by UUID
					resource.TestCheckResourceAttr("data.libvirt_domain.by_uuid", "name", name),
					resource.TestCheckResourceAttrPair("data.libvirt_domain.by_uuid", "uuid", "libvirt_domain.test", "uuid"),
					resource.TestCheckResourceAttr("data.libvirt_domain.by_uuid", "devices.interfaces.#", "1"),

					// Persistent definition
					resource.TestCheckResourceAttr("data.libvirt_domain.inactive", "inactive", "true"),
					resource.TestCheckResourceAttr("data.libvirt_domain.inactive", "name", name),
					resource.TestCheckResourceAttr("data.libvirt_domain.inactive", "memory", "524288"),
					resource.TestCheckNoResourceAttr("data.libvirt_domain.inactive", "id"),
				),
			},
		},
	})
}

func TestAccDomainDataSource_requiresExactlyOneLookup(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
data "libvirt_domain" "test" {
}
`,
				ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
			},
			{
				Config: `
data "libvirt_domain" "test" {
  name = "test-domain-datasource"
  uuid = "8f6b1c1e-3a52-4c3e-9a3d-0d2b6f7c1a11"
}
`,
				ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
			},
		},
	})
}

func testAccDomainDataSourceConfig(name string) string {
	return fmt.Sprintf(`
resource "libvirt_domain" "test" {
  name   = %[1]q
  memory = 512
  memory_unit   = "MiB"
  vcpu   = 1
  type   = "kvm"

  os = {
    type    = "hvm"
    type_arch    = "x86_64"
    type_machine = "q35"
  }

  devices = {
    interfaces = [
      {
        model = {
          type = "virtio"
        }
        source = {
          network = {
            network = "default"
          }
        }
      }
    ]
    graphics = [
      {
        vnc = {
          auto_port = true
          listen    = "127.0.0.1"
          passwd    = "vncpass1"
        }
      }
    ]
  }
}

data "libvirt_domain" "by_name" {
  name = libvirt_domain.test.name
}

data "libvirt_domain" "by_uuid" {
  uuid = libvirt_domain.test.uuid
}

data "libvirt_domain" "inactive" {
  name     = libvirt_domain.test.name
  inactive = true
}
`, name)
}
