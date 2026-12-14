# Start NFS now and on boot
resource "truenas_service" "nfs" {
  service = "nfs"
  enable  = true
  running = true
}

# Make sure SSH is off
resource "truenas_service" "ssh" {
  service = "ssh"
  enable  = false
  running = false
}
