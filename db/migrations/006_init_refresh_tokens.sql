create table refresh_tokens (
    id uuid primary key default gen_random_uuid(),
    fk_session_id uuid not null references sessions(id), 
    token_hash text not null,
    issued_at timestamptz not null default now(),
    expries_at timestamptz not null,
    revoked_at timestamptz,
    replaced_by_token_id uuid references refresh_tokens(id),
    reuse_detected_at timestamptz
);

create index rt_session_id_idx on refresh_tokens(fk_session_id);
create index rt_token_exp_at_idx on refresh_tokens(expries_at);
