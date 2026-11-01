-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE';
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_status_check;
ALTER TABLE users ADD CONSTRAINT users_status_check CHECK (status IN ('ACTIVE', 'SUSPENDED'));
CREATE INDEX IF NOT EXISTS idx_users_status ON users(status);

CREATE TABLE coach_applications (
    id BIGSERIAL PRIMARY KEY,
    first_name VARCHAR(100) NOT NULL,
    last_name VARCHAR(100) NOT NULL DEFAULT '',
    email VARCHAR(255) NOT NULL,
    phone VARCHAR(50) NOT NULL DEFAULT '',
    city VARCHAR(100) NOT NULL DEFAULT '',
    experience_years INTEGER NOT NULL DEFAULT 0,
    bio TEXT NOT NULL DEFAULT '',
    motivation TEXT NOT NULL DEFAULT '',
    specialties TEXT[] NOT NULL DEFAULT '{}',
    languages TEXT[] NOT NULL DEFAULT '{}',
    timezone VARCHAR(64) NOT NULL DEFAULT 'Europe/Moscow',
    hourly_rate NUMERIC(10, 2) NOT NULL DEFAULT 0,
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING',
    public_token_hash CHAR(64) NOT NULL UNIQUE,
    reapply_count INTEGER NOT NULL DEFAULT 0,
    admin_note TEXT NOT NULL DEFAULT '',
    rejection_reason TEXT NOT NULL DEFAULT '',
    consent_version VARCHAR(32) NOT NULL,
    consent_at TIMESTAMPTZ NOT NULL,
    reviewed_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at TIMESTAMPTZ,
    invite_sent_at TIMESTAMPTZ,
    accepted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT coach_applications_status_check CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'WITHDRAWN', 'ACCEPTED'))
);

CREATE UNIQUE INDEX uq_coach_applications_pending_email
    ON coach_applications (LOWER(email)) WHERE status = 'PENDING';
CREATE INDEX idx_coach_applications_status_created
    ON coach_applications (status, created_at DESC);
CREATE INDEX idx_coach_applications_email ON coach_applications (LOWER(email));

CREATE TABLE coach_invites (
    id BIGSERIAL PRIMARY KEY,
    application_id BIGINT NOT NULL REFERENCES coach_applications(id) ON DELETE CASCADE,
    email VARCHAR(255) NOT NULL,
    token_hash CHAR(64) NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_coach_invites_active_application
    ON coach_invites (application_id) WHERE used_at IS NULL AND revoked_at IS NULL;
CREATE INDEX idx_coach_invites_email ON coach_invites (LOWER(email));
CREATE INDEX idx_coach_invites_expires_at ON coach_invites (expires_at);

CREATE TABLE coach_application_documents (
    id BIGSERIAL PRIMARY KEY,
    application_id BIGINT NOT NULL REFERENCES coach_applications(id) ON DELETE CASCADE,
    s3_key VARCHAR(512) NOT NULL UNIQUE,
    file_name VARCHAR(255) NOT NULL,
    content_type VARCHAR(100) NOT NULL,
    size_bytes BIGINT NOT NULL DEFAULT 0,
    confirmed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_coach_application_documents_application
    ON coach_application_documents (application_id, created_at);

CREATE TABLE coach_application_events (
    id BIGSERIAL PRIMARY KEY,
    application_id BIGINT NOT NULL REFERENCES coach_applications(id) ON DELETE CASCADE,
    event_type VARCHAR(50) NOT NULL,
    actor_type VARCHAR(20) NOT NULL DEFAULT 'SYSTEM',
    actor_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    payload JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_coach_application_events_application
    ON coach_application_events (application_id, created_at DESC);

CREATE TABLE email_outbox (
    id BIGSERIAL PRIMARY KEY,
    to_email VARCHAR(255) NOT NULL,
    subject VARCHAR(255) NOT NULL,
    body TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING',
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT '',
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT email_outbox_status_check CHECK (status IN ('PENDING', 'SENDING', 'SENT', 'FAILED'))
);

CREATE INDEX idx_email_outbox_due ON email_outbox (status, next_attempt_at);

-- +goose Down
DROP TABLE IF EXISTS email_outbox;
DROP TABLE IF EXISTS coach_application_events;
DROP TABLE IF EXISTS coach_application_documents;
DROP TABLE IF EXISTS coach_invites;
DROP TABLE IF EXISTS coach_applications;
DROP INDEX IF EXISTS idx_users_status;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_status_check;
ALTER TABLE users DROP COLUMN IF EXISTS status;
