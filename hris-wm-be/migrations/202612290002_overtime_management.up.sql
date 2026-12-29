CREATE TABLE overtime_requests (
  id text PRIMARY KEY,
  employee_id text NOT NULL REFERENCES employee_directory(id) ON DELETE RESTRICT,
  user_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  work_date date NOT NULL,
  start_time text NOT NULL,
  end_time text NOT NULL,
  ranges_json jsonb NOT NULL DEFAULT '[]'::jsonb,
  timeline_ranges_json jsonb NOT NULL DEFAULT '[]'::jsonb,
  eligible_timeline_ranges_json jsonb NOT NULL DEFAULT '[]'::jsonb,
  eligible_ranges_json jsonb NOT NULL DEFAULT '[]'::jsonb,
  by_date_json jsonb NOT NULL DEFAULT '[]'::jsonb,
  shift_snapshot_json jsonb NOT NULL DEFAULT '{}'::jsonb,
  breakdown_before integer NOT NULL DEFAULT 0,
  breakdown_after integer NOT NULL DEFAULT 0,
  breakdown_other integer NOT NULL DEFAULT 0,
  breakdown_excluded integer NOT NULL DEFAULT 0,
  minutes integer NOT NULL CHECK (minutes > 0),
  approved_minutes integer CHECK (approved_minutes IS NULL OR approved_minutes > 0),
  requested_compensation text NOT NULL CHECK (requested_compensation IN ('Payable', 'Convertible')),
  disposition text NOT NULL DEFAULT '' CHECK (disposition IN ('', 'Payable', 'Convertible')),
  rate_snapshot_json jsonb NOT NULL DEFAULT '{}'::jsonb,
  payable_amount bigint,
  reason text NOT NULL CHECK (length(trim(reason)) > 0),
  attachment_name text NOT NULL DEFAULT '',
  attachment_key text NOT NULL DEFAULT '',
  attachment_content_type text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'Pending HR' CHECK (status IN ('Pending HR', 'Approved', 'Rejected', 'Cancelled')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX overtime_requests_emp_date_idx ON overtime_requests(employee_id, work_date);
CREATE INDEX overtime_requests_user_status_idx ON overtime_requests(user_id, status);
CREATE INDEX overtime_requests_status_idx ON overtime_requests(status, created_at DESC);

CREATE TABLE overtime_request_events (
  id text PRIMARY KEY,
  request_id text NOT NULL REFERENCES overtime_requests(id) ON DELETE CASCADE,
  action text NOT NULL,
  reason text NOT NULL DEFAULT '',
  actor_id text REFERENCES users(id) ON DELETE SET NULL,
  actor_name text NOT NULL DEFAULT 'System',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX overtime_request_events_req_idx ON overtime_request_events(request_id, created_at);

CREATE TABLE overtime_conversions (
  id text PRIMARY KEY,
  employee_id text NOT NULL REFERENCES employee_directory(id) ON DELETE RESTRICT,
  user_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  quantity numeric(6,1) NOT NULL CHECK (quantity > 0),
  minutes integer NOT NULL CHECK (minutes > 0),
  days numeric(6,1) NOT NULL CHECK (days > 0),
  rate_minutes_per_day integer NOT NULL CHECK (rate_minutes_per_day > 0),
  valid_months integer NOT NULL CHECK (valid_months > 0),
  reason text NOT NULL CHECK (length(trim(reason)) > 0),
  status text NOT NULL DEFAULT 'Approved' CHECK (status IN ('Approved')),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX overtime_conversions_emp_idx ON overtime_conversions(employee_id, created_at DESC);

CREATE TABLE overtime_rate_policies (
  id text PRIMARY KEY,
  effective_date date NOT NULL UNIQUE,
  standard_rate bigint NOT NULL CHECK (standard_rate > 0),
  cleaning_rate bigint NOT NULL CHECK (cleaning_rate > 0),
  reason text NOT NULL CHECK (length(trim(reason)) > 0),
  actor_name text NOT NULL DEFAULT 'System',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE overtime_conversion_policies (
  id integer PRIMARY KEY CHECK (id = 1),
  enabled boolean NOT NULL DEFAULT false,
  minutes_per_day integer NOT NULL DEFAULT 480 CHECK (minutes_per_day BETWEEN 1 AND 1440),
  step numeric(3,1) NOT NULL DEFAULT 0.5 CHECK (step IN (0.5, 1.0)),
  valid_months integer NOT NULL DEFAULT 12 CHECK (valid_months BETWEEN 1 AND 36),
  updated_by text REFERENCES users(id) ON DELETE SET NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO overtime_rate_policies (id, effective_date, standard_rate, cleaning_rate, reason, actor_name) VALUES
  ('OTR-DEFAULT', '2000-01-01', 40000, 20000, 'WM proposed rates (prototype)', 'System')
ON CONFLICT (effective_date) DO NOTHING;

INSERT INTO overtime_conversion_policies (id, enabled, minutes_per_day, step, valid_months) VALUES
  (1, false, 480, 0.5, 12)
ON CONFLICT (id) DO NOTHING;

INSERT INTO permissions (id, permission_key, description) VALUES
  ('perm_overtime_self_view', 'overtime.self.view', 'View own overtime and conversion history'),
  ('perm_overtime_self_submit', 'overtime.self.submit', 'Submit overtime and direct conversion to leave'),
  ('perm_overtime_manage_view', 'overtime.manage.view', 'View overtime management inbox'),
  ('perm_overtime_manage_review', 'overtime.manage.review', 'Approve or reject overtime requests'),
  ('perm_overtime_manage_configure', 'overtime.manage.configure', 'Configure overtime pay rates and conversion policy')
ON CONFLICT (permission_key) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
  SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
  WHERE r.role_key IN ('employee', 'hr_staff', 'line_manager')
    AND p.permission_key IN ('overtime.self.view', 'overtime.self.submit')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
  SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
  WHERE r.role_key = 'hr_staff'
    AND p.permission_key IN ('overtime.manage.view', 'overtime.manage.review', 'overtime.manage.configure')
ON CONFLICT DO NOTHING;
