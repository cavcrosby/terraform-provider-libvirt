# Look up a domain by name (live definition)
data "libvirt_domain" "example" {
  name = "my-vm"
}

# Look up a domain by UUID, reading its persistent (inactive) definition
data "libvirt_domain" "persistent" {
  uuid     = "8f6b1c1e-3a52-4c3e-9a3d-0d2b6f7c1a11"
  inactive = true
}

output "memory" {
  description = "Memory of the domain, in units of memory_unit"
  value       = "${data.libvirt_domain.example.memory} ${data.libvirt_domain.example.memory_unit}"
}

output "mac_addresses" {
  description = "MAC addresses of the domain's network interfaces"
  value       = [for iface in data.libvirt_domain.example.devices.interfaces : iface.mac.address]
}

output "disk_targets" {
  description = "Target device names of the domain's disks"
  value       = [for disk in data.libvirt_domain.example.devices.disks : disk.target.dev]
}
