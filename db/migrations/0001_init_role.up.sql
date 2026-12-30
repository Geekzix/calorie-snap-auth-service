create table roles (
    id uuid primary key default gen_random_uuid(),
    name varchar(50) not null unique,
    description varchar(100) not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);
