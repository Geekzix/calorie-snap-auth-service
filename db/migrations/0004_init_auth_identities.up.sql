create table auth_identities (
    id uuid primary key, --uuidv7
    user_id uuid not null references users(id),
    provider_id smallint not null references auth_providers(id),
    provider_subject text not null,
    provider_email text,
    provider_email_verified boolean not null default false,
    created_at timestamptz not null default now(),
    last_login_at timestamptz,
    password_hash text null,
    is_deleted boolean not null default false,
    constraint auth_identities_provider_sub_unique unique(provider_id, provider_subject),
    constraint auth_identities_user_provider_unique unique(user_id, provider_id)
);

create index auth_identities_user_id_idx on auth_identities(user_id);
