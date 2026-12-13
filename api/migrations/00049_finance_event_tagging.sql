-- +goose Up
-- Tag Fund Entries with Calendar Events without requiring a Budget or Heading (ADR 0009, #187).
-- Entries remain strictly append-only (ce_app keeps only SELECT and INSERT).

ALTER TABLE event_budgets
    ADD CONSTRAINT event_budgets_tenant_id_id_event_id_key UNIQUE (tenant_id, id, event_id);

ALTER TABLE finance_entries
    ADD COLUMN event_id uuid;

UPDATE finance_entries fe
SET event_id = eb.event_id
FROM event_budgets eb
WHERE fe.tenant_id = eb.tenant_id
  AND fe.event_budget_id = eb.id
  AND fe.event_budget_id IS NOT NULL;

ALTER TABLE finance_entries
    DROP CONSTRAINT finance_entries_event_link_pair_check,
    DROP CONSTRAINT finance_entries_event_budget_fkey,
    ADD CONSTRAINT finance_entries_event_link_pair_check
        CHECK (
            (event_budget_id IS NULL OR event_id IS NOT NULL)
            AND (heading_id IS NULL OR (event_id IS NOT NULL AND event_budget_id IS NOT NULL))
        ),
    ADD CONSTRAINT finance_entries_event_fkey
        FOREIGN KEY (tenant_id, event_id) REFERENCES events (tenant_id, id) ON DELETE RESTRICT,
    ADD CONSTRAINT finance_entries_event_budget_fkey
        FOREIGN KEY (tenant_id, event_budget_id, event_id) REFERENCES event_budgets (tenant_id, id, event_id) ON DELETE RESTRICT;

CREATE INDEX finance_entries_event_idx
    ON finance_entries (tenant_id, event_id)
    WHERE event_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS finance_entries_event_idx;
ALTER TABLE finance_entries
    DROP CONSTRAINT finance_entries_event_budget_fkey,
    DROP CONSTRAINT finance_entries_event_fkey,
    DROP CONSTRAINT finance_entries_event_link_pair_check,
    ADD CONSTRAINT finance_entries_event_link_pair_check
        CHECK ((event_budget_id IS NULL) = (heading_id IS NULL)),
    ADD CONSTRAINT finance_entries_event_budget_fkey
        FOREIGN KEY (tenant_id, event_budget_id) REFERENCES event_budgets (tenant_id, id) ON DELETE RESTRICT,
    DROP COLUMN event_id;

ALTER TABLE event_budgets
    DROP CONSTRAINT event_budgets_tenant_id_id_event_id_key;
