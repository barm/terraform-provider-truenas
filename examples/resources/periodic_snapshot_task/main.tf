# Daily recursive snapshots at midnight, kept for 30 days
resource "truenas_periodic_snapshot_task" "media" {
  dataset        = "tank/media"
  recursive      = true
  lifetime_value = 30
  lifetime_unit  = "DAY"
  naming_schema  = "auto-%Y-%m-%d_%H-%M"

  schedule {
    minute = "0"
    hour   = "0"
  }
}

# Hourly snapshots during working hours on weekdays, kept for 2 weeks
resource "truenas_periodic_snapshot_task" "projects" {
  dataset = "tank/projects"

  schedule {
    minute = "0"
    hour   = "*"
    dow    = "1-5"
    begin  = "08:00"
    end    = "18:00"
  }
}
