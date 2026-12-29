ALTER TABLE license_payments
  ALTER COLUMN amount_som TYPE BIGINT,
  ALTER COLUMN requested_customer_count TYPE BIGINT;

ALTER TABLE admin_invites
  ALTER COLUMN max_uses TYPE BIGINT,
  ALTER COLUMN uses TYPE BIGINT;
