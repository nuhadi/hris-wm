ALTER TABLE attendance_events
  DROP COLUMN IF EXISTS anomaly_flags,
  DROP COLUMN IF EXISTS selfie_key,
  DROP COLUMN IF EXISTS client_ip,
  DROP COLUMN IF EXISTS longitude,
  DROP COLUMN IF EXISTS latitude;

ALTER TABLE attendance_locations
  DROP COLUMN IF EXISTS require_selfie,
  DROP COLUMN IF EXISTS require_dynamic_qr;
