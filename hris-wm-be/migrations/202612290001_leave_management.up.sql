CREATE TABLE leave_policies (
  code text PRIMARY KEY CHECK (code ~ '^[A-Z0-9_-]{1,15}$'),
  name text NOT NULL CHECK (length(trim(name)) > 0),
  unit text NOT NULL DEFAULT 'quota' CHECK (unit IN ('quota', 'unlimited')),
  default_quota numeric(6,1) NOT NULL DEFAULT 0 CHECK (default_quota >= 0),
  eligibility_months integer NOT NULL DEFAULT 0 CHECK (eligibility_months BETWEEN 0 AND 120),
  renewal_mode text NOT NULL DEFAULT 'Never' CHECK (renewal_mode IN ('Anniversary', 'Fixed Date', 'Never')),
  renewal_mmdd text NOT NULL DEFAULT '01-01',
  first_grant_policy text NOT NULL DEFAULT 'At eligibility' CHECK (first_grant_policy IN ('At eligibility', 'Next renewal', 'Prorated')),
  carry_over boolean NOT NULL DEFAULT false,
  paid boolean NOT NULL DEFAULT true,
  attachment_required boolean NOT NULL DEFAULT false,
  active boolean NOT NULL DEFAULT true,
  updated_by text REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE leave_ledger (
  id text PRIMARY KEY,
  idempotency_key text UNIQUE,
  employee_id text NOT NULL REFERENCES employee_directory(id) ON DELETE RESTRICT,
  policy_code text NOT NULL REFERENCES leave_policies(code) ON DELETE RESTRICT,
  tx_type text NOT NULL CHECK (tx_type IN ('Renewal', 'Leave Used', 'Manual Adjustment', 'Overtime Conversion')),
  amount numeric(6,1) NOT NULL CHECK (amount <> 0),
  effective_date date NOT NULL,
  effective_leave_date date,
  expires_at date,
  reason text NOT NULL DEFAULT '',
  actor_id text REFERENCES users(id) ON DELETE SET NULL,
  actor_name text NOT NULL DEFAULT 'System',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX leave_ledger_emp_policy_idx ON leave_ledger(employee_id, policy_code, effective_date);

CREATE TABLE leave_requests (
  id text PRIMARY KEY,
  employee_id text NOT NULL REFERENCES employee_directory(id) ON DELETE RESTRICT,
  user_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  policy_code text NOT NULL REFERENCES leave_policies(code) ON DELETE RESTRICT,
  policy_name text NOT NULL,
  paid boolean NOT NULL DEFAULT true,
  start_date date NOT NULL,
  end_date date NOT NULL,
  work_dates jsonb NOT NULL DEFAULT '[]'::jsonb,
  days numeric(6,1) NOT NULL CHECK (days > 0),
  is_half_day boolean NOT NULL DEFAULT false,
  reason text NOT NULL CHECK (length(trim(reason)) > 0),
  attachment_name text NOT NULL DEFAULT '',
  attachment_key text NOT NULL DEFAULT '',
  attachment_content_type text NOT NULL DEFAULT '',
  balance_start date,
  balance_expiry date,
  status text NOT NULL DEFAULT 'Pending HR' CHECK (status IN ('Pending Manager', 'Pending HR', 'Approved', 'Rejected', 'Cancelled')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (end_date >= start_date)
);

CREATE INDEX leave_requests_emp_dates_idx ON leave_requests(employee_id, start_date, end_date);
CREATE INDEX leave_requests_user_status_idx ON leave_requests(user_id, status);
CREATE INDEX leave_requests_status_idx ON leave_requests(status, created_at DESC);

CREATE TABLE leave_request_events (
  id text PRIMARY KEY,
  request_id text NOT NULL REFERENCES leave_requests(id) ON DELETE CASCADE,
  action text NOT NULL,
  reason text NOT NULL DEFAULT '',
  actor_id text REFERENCES users(id) ON DELETE SET NULL,
  actor_name text NOT NULL DEFAULT 'System',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX leave_request_events_req_idx ON leave_request_events(request_id, created_at);

INSERT INTO leave_policies (code, name, unit, default_quota, eligibility_months, renewal_mode, renewal_mmdd, first_grant_policy, carry_over, paid, attachment_required, active) VALUES
  ('AL', 'Annual Leave', 'quota', 12, 12, 'Anniversary', '01-01', 'At eligibility', false, true, false, true),
  ('SL', 'Sick Leave', 'unlimited', 0, 0, 'Never', '01-01', 'At eligibility', false, true, true, true),
  ('UL', 'Unpaid Leave', 'unlimited', 0, 0, 'Never', '01-01', 'At eligibility', false, false, false, true),
  ('CL', 'Compensatory Leave', 'quota', 0, 0, 'Never', '01-01', 'At eligibility', false, true, false, true)
ON CONFLICT (code) DO NOTHING;

INSERT INTO permissions (id, permission_key, description) VALUES
  ('perm_leave_self_view', 'leave.self.view', 'View own leave balance and requests'),
  ('perm_leave_self_submit', 'leave.self.submit', 'Submit and cancel own leave requests'),
  ('perm_leave_manage_view', 'leave.manage.view', 'View leave management and approval inbox'),
  ('perm_leave_manage_review', 'leave.manage.review', 'Approve or reject leave requests'),
  ('perm_leave_manage_configure', 'leave.manage.configure', 'Manage leave types and policies'),
  ('perm_leave_manage_adjust', 'leave.manage.adjust', 'Adjust employee leave quota and run renewal')
ON CONFLICT (permission_key) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
  SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
  WHERE r.role_key IN ('employee', 'hr_staff', 'line_manager')
    AND p.permission_key IN ('leave.self.view', 'leave.self.submit')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
  SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
  WHERE r.role_key = 'line_manager'
    AND p.permission_key IN ('leave.manage.view', 'leave.manage.review')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
  SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
  WHERE r.role_key = 'hr_staff'
    AND p.permission_key IN ('leave.manage.view', 'leave.manage.review', 'leave.manage.configure', 'leave.manage.adjust')
ON CONFLICT DO NOTHING;
