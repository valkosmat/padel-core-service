-- +goose Up
-- +goose StatementBegin
CREATE TABLE videos (
                        id SERIAL PRIMARY KEY,
                        owner_id INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                        s3_key VARCHAR(512) NOT NULL, -- Путь к файлу в S3 (например, "uploads/user_12/video_abc.mp4")
                        status VARCHAR(30) NOT NULL DEFAULT 'PENDING', -- PENDING, ANALYZING, COMPLETED, FAILED
                        duration_seconds INT DEFAULT 0,
                        created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE orders (
                        id SERIAL PRIMARY KEY,
                        student_id INT NOT NULL REFERENCES users(id),
                        coach_id INT NOT NULL REFERENCES users(id),
                        video_id INT NOT NULL REFERENCES videos(id),
                        status VARCHAR(30) NOT NULL DEFAULT 'DRAFT', -- DRAFT, PAYMENT_HOLD, IN_PROGRESS, COMPLETED, CANCELED
                        amount NUMERIC(10, 2) NOT NULL,
                        created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                        updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Таблица для нарезок, которые создаст ИИ-воркер после анализа матча
CREATE TABLE video_clips (
                             id SERIAL PRIMARY KEY,
                             parent_video_id INT NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
                             s3_key VARCHAR(512) NOT NULL,
                             start_time_seconds INT NOT NULL,
                             end_time_seconds INT NOT NULL,
                             clip_type VARCHAR(50), -- "SMASH", "BANDEJA", "VIBORA", "LONG_RALLY"
                             created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS video_clips;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS videos;
-- +goose StatementEnd