ALTER TABLE attendance_locations
  ADD COLUMN IF NOT EXISTS require_dynamic_qr boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS require_selfie boolean NOT NULL DEFAULT false;

ALTER TABLE attendance_events
  ADD COLUMN IF NOT EXISTS latitude double precision,
  ADD COLUMN IF NOT EXISTS longitude double precision,
  ADD COLUMN IF NOT EXISTS client_ip text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS selfie_key text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS anomaly_flags text[] NOT NULL DEFAULT '{}';
