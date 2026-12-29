ALTER TABLE license_payments DROP CONSTRAINT IF EXISTS license_payments_amount_som_check;
ALTER TABLE license_payments ADD CONSTRAINT license_payments_amount_som_check CHECK (amount_som > 0);
ALTER TABLE license_payments
  ADD COLUMN IF NOT EXISTS requested_customer_count INTEGER,
  ADD COLUMN IF NOT EXISTS requested_plan TEXT,
  ADD COLUMN IF NOT EXISTS invite_token TEXT;

ALTER TABLE admin_invites
  ADD COLUMN IF NOT EXISTS plan TEXT NOT NULL DEFAULT 'private',
  ADD COLUMN IF NOT EXISTS entitlement_expires_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS payment_id BIGINT REFERENCES license_payments(id);

CREATE INDEX IF NOT EXISTS idx_admin_invites_payment ON admin_invites(payment_id);
