INSERT INTO roles (name, description)
VALUES
    ('admin', 'Administrative access'),
    ('normal-user', 'Standard user access'),
    ('member', 'Member access')
ON CONFLICT (name) DO NOTHING;
