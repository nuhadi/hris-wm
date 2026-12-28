ALTER TABLE attendance_locations
  ADD COLUMN IF NOT EXISTS require_wifi boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS allowed_ips text[] NOT NULL DEFAULT '{}';
