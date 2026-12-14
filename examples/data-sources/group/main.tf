# Look up a builtin group by name
data "truenas_group" "dialout" {
  name = "dialout"
}

# Or by GID
data "truenas_group" "gid_20" {
  gid = 20
}

output "dialout_id" {
  value = data.truenas_group.dialout.id
}
