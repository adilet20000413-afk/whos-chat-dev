ALTER TABLE service_admins
  ADD COLUMN IF NOT EXISTS license_amount_som INTEGER NOT NULL DEFAULT 5000,
  ADD COLUMN IF NOT EXISTS license_paid_at TIMESTAMPTZ;

ALTER TABLE archive_entitlements
  ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS payment_request_id BIGINT;

CREATE TABLE IF NOT EXISTS license_payments (
  id BIGSERIAL PRIMARY KEY,
  payer_user_id BIGINT NOT NULL,
  admin_user_id BIGINT NOT NULL REFERENCES service_admins(telegram_user_id) ON DELETE CASCADE,
  customer_user_id BIGINT,
  amount_som INTEGER NOT NULL DEFAULT 5000 CHECK (amount_som = 5000),
  purpose TEXT NOT NULL CHECK (purpose IN ('admin_license','customer_access')),
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
  receipt_file_id TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  reviewed_at TIMESTAMPTZ,
  reviewed_by BIGINT,
  license_expires_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_license_payments_status ON license_payments(status,created_at);
CREATE INDEX IF NOT EXISTS idx_license_payments_admin ON license_payments(admin_user_id,created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_one_pending_license_payment
  ON license_payments(payer_user_id,purpose) WHERE status='pending';

CREATE INDEX IF NOT EXISTS idx_entitlements_customer_active
  ON archive_entitlements(customer_user_id,status,expires_at);
