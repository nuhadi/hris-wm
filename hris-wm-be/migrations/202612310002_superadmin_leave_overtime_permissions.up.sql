INSERT INTO role_permissions (role_id, permission_id)
  SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
  WHERE r.role_key = 'superadmin'
    AND p.permission_key IN (
      'leave.manage.view',
      'leave.manage.review',
      'leave.manage.configure',
      'leave.manage.adjust',
      'overtime.manage.view',
      'overtime.manage.review',
      'overtime.manage.configure'
    )
ON CONFLICT DO NOTHING;
