-- +goose Up
CREATE TABLE events (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           uuid NOT NULL REFERENCES organizations (id),
    school_year_id      uuid NOT NULL,
    title               text NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 200),
    starts_on           date NOT NULL,
    ends_on             date NOT NULL CHECK (ends_on >= starts_on),
    start_time          time,
    end_time            time,
    location            text CHECK (location IS NULL OR char_length(btrim(location)) BETWEEN 1 AND 200),
    description         text CHECK (description IS NULL OR char_length(btrim(description)) BETWEEN 1 AND 2000),
    category            text NOT NULL CHECK (category IN ('deportiva', 'cultural', 'solidaria', 'institucional', 'recreativa')),
    awards_points       boolean NOT NULL DEFAULT false,
    status              text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'cancelled')),
    cancellation_reason text CHECK (cancellation_reason IS NULL OR (status = 'cancelled' AND char_length(btrim(cancellation_reason)) BETWEEN 1 AND 500)),
    schedule_enabled    boolean NOT NULL DEFAULT false,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, school_year_id) REFERENCES school_years (tenant_id, id) ON DELETE RESTRICT,
    CHECK (end_time IS NULL OR start_time IS NOT NULL),
    CHECK (starts_on <> ends_on OR start_time IS NULL OR end_time IS NULL OR end_time >= start_time)
);

CREATE INDEX events_tenant_year_starts_idx
    ON events (tenant_id, school_year_id, starts_on ASC, id ASC);

CREATE INDEX events_tenant_year_status_idx
    ON events (tenant_id, school_year_id, status, starts_on ASC, id ASC);

GRANT SELECT, INSERT, UPDATE ON events TO ce_app;

ALTER TABLE events ENABLE ROW LEVEL SECURITY;
ALTER TABLE events FORCE ROW LEVEL SECURITY;
CREATE POLICY events_tenant_isolation ON events
    TO ce_app
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE event_budgets ADD COLUMN event_id uuid;

-- Ensure every School with pre-existing event_budgets has an active School year for backfill.
WITH missing_tenants AS (
    SELECT b.tenant_id, to_char(min(b.starts_on), 'YYYY') AS base_year
    FROM event_budgets b
    WHERE NOT EXISTS (
        SELECT 1
        FROM school_years sy
        WHERE sy.tenant_id = b.tenant_id AND sy.status = 'active'
    )
    GROUP BY b.tenant_id
)
INSERT INTO school_years (tenant_id, name, status)
SELECT mt.tenant_id, picked.candidate, 'active'
FROM missing_tenants mt
CROSS JOIN LATERAL (
    SELECT candidate
    FROM (
        VALUES
            (mt.base_year, 1),
            (mt.base_year || ' (migrado)', 2),
            (mt.base_year || ' (' || substr(md5(mt.tenant_id::text), 1, 6) || ')', 3),
            (mt.base_year || '-' || substr(gen_random_uuid()::text, 1, 8), 4)
    ) AS candidates(candidate, ord)
    WHERE NOT EXISTS (
        SELECT 1
        FROM school_years sy
        WHERE sy.tenant_id = mt.tenant_id
          AND lower(btrim(sy.name)) = lower(btrim(candidates.candidate))
    )
    ORDER BY candidates.ord
    LIMIT 1
) AS picked;

UPDATE event_budgets
SET event_id = gen_random_uuid()
WHERE event_id IS NULL;

INSERT INTO events (
    id,
    tenant_id,
    school_year_id,
    title,
    starts_on,
    ends_on,
    category,
    awards_points,
    status,
    schedule_enabled,
    created_at,
    updated_at
)
SELECT
    b.event_id,
    b.tenant_id,
    sy.id,
    btrim(left(btrim(b.name), 200)),
    b.starts_on,
    b.ends_on,
    'institucional',
    false,
    'draft',
    false,
    b.created_at,
    b.created_at
FROM event_budgets b
JOIN LATERAL (
    SELECT id
    FROM school_years sy
    WHERE sy.tenant_id = b.tenant_id
    ORDER BY (sy.status = 'active') DESC, sy.created_at DESC, sy.id DESC
    LIMIT 1
) sy ON true;

ALTER TABLE event_budgets ALTER COLUMN event_id SET NOT NULL;

ALTER TABLE event_budgets
    ADD CONSTRAINT event_budgets_event_fkey
    FOREIGN KEY (tenant_id, event_id) REFERENCES events (tenant_id, id) ON DELETE RESTRICT;

CREATE UNIQUE INDEX event_budgets_tenant_event_uidx
    ON event_budgets (tenant_id, event_id);

-- +goose Down
DROP INDEX IF EXISTS event_budgets_tenant_event_uidx;
ALTER TABLE event_budgets DROP CONSTRAINT IF EXISTS event_budgets_event_fkey;
ALTER TABLE event_budgets DROP COLUMN IF EXISTS event_id;
DROP TABLE events;
