-- +goose Up
-- +goose StatementBegin
CREATE TABLE users (
                       id SERIAL PRIMARY KEY,
                       email VARCHAR(255) UNIQUE NOT NULL,
                       password_hash VARCHAR(255) NOT NULL,
                       role VARCHAR(20) NOT NULL DEFAULT 'STUDENT', -- STUDENT, COACH, ADMIN
                       first_name VARCHAR(100),
                       last_name VARCHAR(100),
                       created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                       updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE coach_profiles (
                                user_id INT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
                                bio TEXT,
                                hourly_rate NUMERIC(10, 2) NOT NULL DEFAULT 0.00, -- Строго NUMERIC для денег!
                                created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
                                updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS coach_profiles;
DROP TABLE IF EXISTS users;
-- +goose StatementEnd