INSERT INTO roles(id, role_key, name, description, is_system_default, is_assignable)
VALUES (
  'role_super_it_admin',
  'superitadmin',
  'Super IT Admin',
  'System managed IT administrator above Superadmin; can create and manage Superadmin accounts.',
  true,
  false
)
ON CONFLICT (role_key) DO NOTHING;

INSERT INTO role_permissions(role_id, permission_id)
SELECT r_new.id, rp.permission_id
FROM roles r_new
JOIN role_permissions rp ON true
JOIN roles r_sa ON r_sa.id = rp.role_id
WHERE r_new.role_key = 'superitadmin'
  AND r_sa.role_key = 'superadmin'
ON CONFLICT (role_id, permission_id) DO NOTHING;
