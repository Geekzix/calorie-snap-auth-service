CREATE TABLE otp_challenges (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    purpose text NOT NULL CHECK (purpose IN ('register')),
    channel text NOT NULL CHECK (channel IN ('email', 'sms', 'push')),
    destination text NOT NULL,
    code_hmac bytea NOT NULL,
    expires_at timestamptz NOT NULL,
    attempt_count smallint NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    max_attempts smallint NOT NULL DEFAULT 5 CHECK (max_attempts > 0),
    resend_count smallint NOT NULL DEFAULT 0 CHECK (resend_count >= 0),
    locked_until timestamptz,
    registration_token_hmac bytea,
    registration_token_expires_at timestamptz,
    used_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX otp_challenges_lookup_idx
    ON otp_challenges (purpose, channel, destination, created_at DESC);

CREATE TABLE otp_send_limits (
    purpose text NOT NULL,
    channel text NOT NULL,
    destination text NOT NULL,
    window_started_at timestamptz NOT NULL,
    send_count smallint NOT NULL CHECK (send_count >= 0),
    locked_until timestamptz,
    PRIMARY KEY (purpose, channel, destination)
);
