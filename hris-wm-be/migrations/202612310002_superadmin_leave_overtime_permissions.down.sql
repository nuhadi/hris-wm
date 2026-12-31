DELETE FROM role_permissions rp
USING roles r, permissions p
WHERE rp.role_id = r.id
  AND rp.permission_id = p.id
  AND r.role_key = 'superadmin'
  AND p.permission_key IN (
    'leave.manage.view',
    'leave.manage.review',
    'leave.manage.configure',
    'leave.manage.adjust',
    'overtime.manage.view',
    'overtime.manage.review',
    'overtime.manage.configure'
  );
