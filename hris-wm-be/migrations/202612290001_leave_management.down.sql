DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id FROM permissions WHERE permission_key IN (
    'leave.self.view',
    'leave.self.submit',
    'leave.manage.view',
    'leave.manage.review',
    'leave.manage.configure',
    'leave.manage.adjust'
  )
);

DELETE FROM permissions
WHERE permission_key IN (
  'leave.self.view',
  'leave.self.submit',
  'leave.manage.view',
  'leave.manage.review',
  'leave.manage.configure',
  'leave.manage.adjust'
);

DROP TABLE IF EXISTS leave_request_events;
DROP TABLE IF EXISTS leave_requests;
DROP TABLE IF EXISTS leave_ledger;
DROP TABLE IF EXISTS leave_policies;
