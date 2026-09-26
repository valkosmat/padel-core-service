-- +goose Up
ALTER TABLE coach_profiles
  ADD COLUMN IF NOT EXISTS avatar_url VARCHAR(500),
  ADD COLUMN IF NOT EXISTS specialties TEXT[],
  ADD COLUMN IF NOT EXISTS languages TEXT[],
  ADD COLUMN IF NOT EXISTS timezone VARCHAR(50) DEFAULT 'Europe/Moscow',
  ADD COLUMN IF NOT EXISTS calendar_url VARCHAR(500);

ALTER TABLE orders
  ADD COLUMN IF NOT EXISTS payment_id VARCHAR(100),
  ADD COLUMN IF NOT EXISTS payment_provider VARCHAR(20),
  ADD COLUMN IF NOT EXISTS webhook_payload JSONB;

CREATE TABLE IF NOT EXISTS clip_comments (
  id BIGSERIAL PRIMARY KEY,
  clip_id BIGINT NOT NULL REFERENCES video_clips(id) ON DELETE CASCADE,
  coach_id INT NOT NULL REFERENCES users(id),
  time_seconds INT NOT NULL,
  text TEXT NOT NULL,
  type VARCHAR(20) NOT NULL DEFAULT 'text',
  payload JSONB,
  created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_clip_comments_clip_time ON clip_comments(clip_id, time_seconds);

-- +goose Down
DROP INDEX IF EXISTS idx_clip_comments_clip_time;
DROP TABLE IF EXISTS clip_comments;

ALTER TABLE orders
  DROP COLUMN IF EXISTS webhook_payload,
  DROP COLUMN IF NOT EXISTS payment_provider,
  DROP COLUMN IF NOT EXISTS payment_id;

ALTER TABLE coach_profiles
  DROP COLUMN IF NOT EXISTS calendar_url,
  DROP COLUMN IF NOT EXISTS timezone,
  DROP COLUMN IF NOT EXISTS languages,
  DROP COLUMN IF NOT EXISTS specialties,
  DROP COLUMN IF NOT EXISTS avatar_url;