create table users (
    id uuid primary key, --uuidv7
    email text not null unique,
    phone text not null unique,
    role_id smallint not null,
    display_name text,
    status text not null default 'active' check (status in ("active", "inactive", "disabled", "deleted")),
    email_verified_at timestamptz,
    is_deleted boolean not null default false,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    foreign key (role_id) references roles(id)
)
