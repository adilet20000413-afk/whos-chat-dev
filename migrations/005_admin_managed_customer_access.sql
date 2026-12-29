ALTER TABLE archive_entitlements DROP CONSTRAINT IF EXISTS archive_entitlements_amount_som_check;
ALTER TABLE archive_entitlements ADD CONSTRAINT archive_entitlements_amount_som_check CHECK (amount_som >= 0);
CREATE UNIQUE INDEX IF NOT EXISTS idx_archive_entitlements_admin_customer
  ON archive_entitlements(admin_user_id,customer_user_id);
