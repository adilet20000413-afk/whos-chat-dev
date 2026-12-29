ALTER TABLE service_admins
  ADD COLUMN IF NOT EXISTS customer_limit INTEGER NOT NULL DEFAULT 1;
ALTER TABLE service_admins
  DROP CONSTRAINT IF EXISTS service_admins_customer_limit_check;
ALTER TABLE service_admins
  ADD CONSTRAINT service_admins_customer_limit_check CHECK (customer_limit BETWEEN 1 AND 10);

ALTER TABLE admin_invites
  ADD COLUMN IF NOT EXISTS duration_months SMALLINT NOT NULL DEFAULT 1;
ALTER TABLE admin_invites
  DROP CONSTRAINT IF EXISTS admin_invites_duration_months_check;
ALTER TABLE admin_invites
  ADD CONSTRAINT admin_invites_duration_months_check CHECK (duration_months IN (1,2,3));
