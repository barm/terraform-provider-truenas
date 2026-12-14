# Read-only share for one subnet, mapping all clients to a local user
resource "truenas_nfs_share" "photos" {
  path         = "/mnt/tank/photos"
  comment      = "Photo library"
  networks     = ["192.168.1.0/24"]
  read_only    = true
  mapall_user  = "brian"
  mapall_group = "dialout"
}

# Read-write share for a single host
resource "truenas_nfs_share" "dvr" {
  path         = "/mnt/tank/dvr"
  hosts        = ["192.168.1.100"]
  mapall_user  = "brian"
  mapall_group = "dialout"
}
