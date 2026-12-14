resource "truenas_nfs_config" "this" {
  allow_nonroot = true
  protocols     = ["NFSV3", "NFSV4"]
}

# Start NFS now and on boot
resource "truenas_service" "nfs" {
  service = "nfs"
  enable  = true
  running = true

  depends_on = [truenas_nfs_config.this]
}
