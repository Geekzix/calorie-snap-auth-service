create table users (
    user_id uuid primary key, --uuidv7
    email text not null unique,
    phone text not null unique,
    fk_role_id smallint not null,
    display_name text,
    avatar_url text,
    status text not null default 'active' check (status in ("active", "inactive", "disabled", "deleted")),
    email_verified_at timestamptz,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    foreign key (fk_role_id) references roles(id)
)
