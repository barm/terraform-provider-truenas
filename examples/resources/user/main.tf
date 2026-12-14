# A service account with a fixed UID, an existing (builtin) primary group,
# no password and no SMB access.
data "truenas_group" "dialout" {
  name = "dialout"
}

resource "truenas_user" "brian" {
  username          = "brian"
  full_name         = "Brian"
  uid               = 1001
  group_id          = data.truenas_group.dialout.id
  groups            = [truenas_group.media.id]
  password_disabled = true
  shell             = "/usr/sbin/nologin"
}

resource "truenas_group" "media" {
  name = "media"
}
