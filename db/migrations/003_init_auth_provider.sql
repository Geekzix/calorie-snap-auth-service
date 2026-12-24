create table auth_providers (
    id smallint generated always as identity primary key,
    code varchar(100) not null unique,
    display_name text not null,
    enabled boolean not null default true,
    created_at timestamptz not null default now()
);

insert into auth_providers (code, display_name)
values
('local', 'Email and password'),
('google', 'Google'),
('microsoft', 'Microsoft');
