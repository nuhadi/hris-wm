DELETE FROM user_roles
WHERE role_id IN (SELECT id FROM roles WHERE role_key = 'ga_staff');

DELETE FROM roles
WHERE role_key = 'ga_staff';
