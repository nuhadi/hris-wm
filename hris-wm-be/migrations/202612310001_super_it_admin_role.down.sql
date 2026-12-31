DELETE FROM role_permissions
WHERE role_id = (SELECT id FROM roles WHERE role_key = 'superitadmin');

DELETE FROM user_roles
WHERE role_id = (SELECT id FROM roles WHERE role_key = 'superitadmin');

DELETE FROM roles
WHERE role_key = 'superitadmin';
