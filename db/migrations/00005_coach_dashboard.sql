-- +goose Up
ALTER TABLE orders ADD COLUMN IF NOT EXISTS analysis_text TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS analysis_video_s3_key VARCHAR(512);
ALTER TABLE orders ADD COLUMN IF NOT EXISTS completed_at TIMESTAMP WITH TIME ZONE;

-- +goose Down
ALTER TABLE orders DROP COLUMN IF EXISTS analysis_text;
ALTER TABLE orders DROP COLUMN IF EXISTS analysis_video_s3_key;
ALTER TABLE orders DROP COLUMN IF EXISTS completed_at;