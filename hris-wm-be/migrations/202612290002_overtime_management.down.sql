DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id FROM permissions WHERE permission_key IN (
    'overtime.self.view',
    'overtime.self.submit',
    'overtime.manage.view',
    'overtime.manage.review',
    'overtime.manage.configure'
  )
);

DELETE FROM permissions
WHERE permission_key IN (
  'overtime.self.view',
  'overtime.self.submit',
  'overtime.manage.view',
  'overtime.manage.review',
  'overtime.manage.configure'
);

DROP TABLE IF EXISTS overtime_conversion_policies;
DROP TABLE IF EXISTS overtime_rate_policies;
DROP TABLE IF EXISTS overtime_conversions;
DROP TABLE IF EXISTS overtime_request_events;
DROP TABLE IF EXISTS overtime_requests;
