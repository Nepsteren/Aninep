-- +goose Up

CREATE TABLE users (
 id BIGSERIAL PRIMARY KEY, email TEXT NOT NULL UNIQUE, username TEXT NOT NULL UNIQUE,
 password_hash TEXT NOT NULL, avatar_url TEXT, telegram_chat_id BIGINT,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE titles (
 id BIGSERIAL PRIMARY KEY, slug TEXT NOT NULL UNIQUE, title TEXT NOT NULL, description TEXT NOT NULL DEFAULT '',
 poster_url TEXT NOT NULL DEFAULT '', banner_url TEXT NOT NULL DEFAULT '',
 format TEXT NOT NULL CHECK(format IN ('TV','MOVIE','OVA','ONA','SPECIAL')),
 status TEXT NOT NULL CHECK(status IN ('ONGOING','RELEASED','ANNOUNCED')),
 country TEXT NOT NULL DEFAULT 'Japan', year INT NOT NULL DEFAULT 2025,
 rating NUMERIC(3,1) NOT NULL DEFAULT 0, views_count BIGINT NOT NULL DEFAULT 0,
 is_featured BOOLEAN NOT NULL DEFAULT false, created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE genres (id BIGSERIAL PRIMARY KEY, slug TEXT NOT NULL UNIQUE, name TEXT NOT NULL);
CREATE TABLE title_genres (title_id BIGINT REFERENCES titles(id) ON DELETE CASCADE, genre_id BIGINT REFERENCES genres(id) ON DELETE CASCADE, PRIMARY KEY(title_id,genre_id));
CREATE TABLE studios (id BIGSERIAL PRIMARY KEY, slug TEXT NOT NULL UNIQUE, name TEXT NOT NULL);
CREATE TABLE episodes (
 id BIGSERIAL PRIMARY KEY, title_id BIGINT NOT NULL REFERENCES titles(id) ON DELETE CASCADE,
 number NUMERIC(6,2) NOT NULL, name TEXT NOT NULL DEFAULT '', created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(title_id,number)
);
CREATE TABLE episode_variants (
 id BIGSERIAL PRIMARY KEY, episode_id BIGINT NOT NULL REFERENCES episodes(id) ON DELETE CASCADE,
 kind TEXT NOT NULL CHECK(kind IN ('dub','sub')), studio_id BIGINT NOT NULL REFERENCES studios(id),
 hls_manifest_url TEXT NOT NULL, intro_start_sec INT NOT NULL DEFAULT 0, intro_end_sec INT NOT NULL DEFAULT 0,
 outro_start_sec INT NOT NULL DEFAULT 0, published_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE comments (
 id BIGSERIAL PRIMARY KEY, title_id BIGINT NOT NULL REFERENCES titles(id) ON DELETE CASCADE,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE, body TEXT NOT NULL CHECK(length(body) BETWEEN 1 AND 2000),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE watch_progress (
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 episode_id BIGINT NOT NULL REFERENCES episodes(id) ON DELETE CASCADE,
 variant_id BIGINT NOT NULL REFERENCES episode_variants(id) ON DELETE CASCADE,
 position_sec DOUBLE PRECISION NOT NULL DEFAULT 0, updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(user_id,episode_id)
);
CREATE TABLE subscriptions (
 user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 status TEXT NOT NULL DEFAULT 'inactive', expires_at TIMESTAMPTZ, updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE payments (
 id BIGSERIAL PRIMARY KEY, payment_id TEXT NOT NULL UNIQUE, user_id BIGINT NOT NULL REFERENCES users(id),
 amount_rub INT NOT NULL DEFAULT 0, days INT NOT NULL CHECK(days > 0), created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX episode_variants_published_idx ON episode_variants(published_at DESC);
CREATE INDEX comments_created_idx ON comments(created_at DESC);
CREATE INDEX titles_views_idx ON titles(views_count DESC);
