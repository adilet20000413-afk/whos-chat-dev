CREATE TABLE IF NOT EXISTS admin_licenses (
    id BIGSERIAL PRIMARY KEY,
    invite_code TEXT NOT NULL UNIQUE,
    telegram_user_id BIGINT UNIQUE,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','active','expired','revoked')),
    duration_months INTEGER NOT NULL CHECK (duration_months BETWEEN 1 AND 3),
    price_som NUMERIC(12,2) NOT NULL DEFAULT 0 CHECK (price_som >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    activated_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS customer_assignments (
    customer_user_id BIGINT PRIMARY KEY,
    admin_license_id BIGINT NOT NULL REFERENCES admin_licenses(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE business_accounts
    ADD COLUMN IF NOT EXISTS assigned_admin_license_id BIGINT
    REFERENCES admin_licenses(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_business_accounts_admin_license
    ON business_accounts(assigned_admin_license_id);
CREATE INDEX IF NOT EXISTS idx_customer_assignments_admin
    ON customer_assignments(admin_license_id);
