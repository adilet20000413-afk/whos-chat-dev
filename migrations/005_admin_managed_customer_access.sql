ALTER TABLE archive_entitlements DROP CONSTRAINT IF EXISTS archive_entitlements_amount_som_check;
ALTER TABLE archive_entitlements ADD CONSTRAINT archive_entitlements_amount_som_check CHECK (amount_som >= 0);
