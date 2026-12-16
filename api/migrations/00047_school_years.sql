-- +goose Up
CREATE TABLE school_years (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           uuid NOT NULL REFERENCES organizations (id),
    name                text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 80),
    status              text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    closed_at           timestamptz,
    champion_course_ids jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(champion_course_ids) = 'array'),
    created_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK ((status = 'active' AND closed_at IS NULL) OR (status = 'closed' AND closed_at IS NOT NULL))
);

CREATE UNIQUE INDEX school_years_one_active_per_tenant_idx
    ON school_years (tenant_id)
    WHERE status = 'active';

CREATE UNIQUE INDEX school_years_tenant_name_ci_idx
    ON school_years (tenant_id, lower(btrim(name)));

CREATE INDEX school_years_tenant_created_idx
    ON school_years (tenant_id, created_at DESC, id DESC);

GRANT SELECT, INSERT, UPDATE ON school_years TO ce_app;

ALTER TABLE school_years ENABLE ROW LEVEL SECURITY;
ALTER TABLE school_years FORCE ROW LEVEL SECURITY;
CREATE POLICY school_years_tenant_isolation ON school_years
    TO ce_app
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE school_years;
