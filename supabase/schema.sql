-- LakhSpot tables. Paste into Supabase > SQL Editor > Run. Safe to re-run.
-- Only the Go server reads and writes these, using the secret key. Row Level
-- Security is on with no policies, so browser-side keys can read nothing.

create table if not exists public.players (
  id          uuid primary key references auth.users (id) on delete cascade,
  nickname    text not null check (char_length(nickname) between 1 and 20),
  created_at  timestamptz not null default now()
);

create table if not exists public.sightings (
  id             text primary key,
  player_id      uuid not null references public.players (id) on delete cascade,
  request_id     text not null,
  model_key      text not null,
  year           integer,
  generation_id  text not null default '',
  condition      text not null default '',
  trim           text not null default '',
  identified_by  text not null,
  mask_mode      text not null,
  image          text not null,
  estimate       jsonb not null,
  created_at     timestamptz not null default now(),
  unique (player_id, request_id)
);

create index if not exists sightings_player_idx on public.sightings (player_id, created_at);

alter table public.players   enable row level security;
alter table public.sightings enable row level security;

revoke all on public.players, public.sightings from anon, authenticated;
grant select, insert, update, delete on public.players, public.sightings to service_role;
