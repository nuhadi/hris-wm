ALTER TABLE attendance_locations
  DROP COLUMN IF EXISTS allowed_ips,
  DROP COLUMN IF EXISTS require_wifi;
