create table sessions (
    id uuid primary key default gen_random_uuid(),
    fk_user_id uuid not null references users(id),
    device_name text,
    platform text,
    app_version text,
    ip_addr text,
    user_agent text,
    status text,
    created_at timestamptz not null default now(),
    last_active_at timestamptz not null default now(),
    expires_at timestamptz not null,
    revoked_at timestamptz,
    revoked_reason text 
);
