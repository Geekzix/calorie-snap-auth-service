create table roles (
    id smallint generated always as identity primary key,
    name varchar(50) not null unique,
    desc varchar(100) not null
)
