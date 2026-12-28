INSERT INTO roles(id, role_key, name, description, is_system_default, is_assignable)
VALUES ('role_ga_staff', 'ga_staff', 'GA Staff', 'General Affairs workflow access when permissions are assigned.', true, true)
ON CONFLICT (id) DO NOTHING;
