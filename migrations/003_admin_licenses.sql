CREATE TABLE IF NOT EXISTS service_admins (
  telegram_user_id BIGINT PRIMARY KEY,
  username TEXT NOT NULL DEFAULT '',
  first_name TEXT NOT NULL DEFAULT '',
  license_expires_at TIMESTAMPTZ,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS admin_invites (
  token TEXT PRIMARY KEY,
  admin_user_id BIGINT NOT NULL REFERENCES service_admins(telegram_user_id) ON DELETE CASCADE,
  max_uses INTEGER NOT NULL DEFAULT 1,
  uses INTEGER NOT NULL DEFAULT 0,
  expires_at TIMESTAMPTZ,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS invited_customers (
  telegram_user_id BIGINT PRIMARY KEY,
  admin_user_id BIGINT NOT NULL REFERENCES service_admins(telegram_user_id) ON DELETE CASCADE,
  username TEXT NOT NULL DEFAULT '',
  first_name TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS archive_entitlements (
  id BIGSERIAL PRIMARY KEY,
  admin_user_id BIGINT NOT NULL REFERENCES service_admins(telegram_user_id) ON DELETE CASCADE,
  customer_user_id BIGINT NOT NULL REFERENCES invited_customers(telegram_user_id) ON DELETE CASCADE,
  plan TEXT NOT NULL CHECK (plan IN ('private','full')),
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','active','rejected','revoked')),
  amount_som INTEGER NOT NULL CHECK (amount_som > 0),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  approved_at TIMESTAMPTZ,
  approved_by BIGINT
);
CREATE INDEX IF NOT EXISTS idx_invited_customers_admin ON invited_customers(admin_user_id);
CREATE INDEX IF NOT EXISTS idx_archive_entitlements_admin ON archive_entitlements(admin_user_id,status);
ALTER TABLE business_accounts ADD COLUMN IF NOT EXISTS customer_user_id BIGINT;
ALTER TABLE business_accounts ADD COLUMN IF NOT EXISTS admin_user_id BIGINT;
CREATE INDEX IF NOT EXISTS idx_business_accounts_customer ON business_accounts(customer_user_id);
