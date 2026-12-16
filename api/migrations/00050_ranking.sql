-- +goose Up
ALTER TABLE events ADD CONSTRAINT events_tenant_year_id_key UNIQUE (tenant_id, school_year_id, id);

CREATE TABLE courses (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid NOT NULL REFERENCES organizations (id),
    school_year_id uuid NOT NULL,
    name           text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 80),
    color          text CHECK (color IS NULL OR char_length(btrim(color)) BETWEEN 1 AND 32),
    badge          text CHECK (badge IS NULL OR char_length(btrim(badge)) BETWEEN 1 AND 32),
    archived_at    timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, school_year_id, id),
    FOREIGN KEY (tenant_id, school_year_id) REFERENCES school_years (tenant_id, id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX courses_tenant_year_name_ci_idx
    ON courses (tenant_id, school_year_id, lower(btrim(name)));

CREATE INDEX courses_tenant_year_idx
    ON courses (tenant_id, school_year_id, created_at ASC, id ASC);

GRANT SELECT, INSERT, UPDATE ON courses TO ce_app;

ALTER TABLE courses ENABLE ROW LEVEL SECURITY;
ALTER TABLE courses FORCE ROW LEVEL SECURITY;
CREATE POLICY courses_tenant_isolation ON courses
    TO ce_app
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE ranking_stages (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid NOT NULL REFERENCES organizations (id),
    school_year_id uuid NOT NULL,
    name           text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    sort_order     integer NOT NULL DEFAULT 0 CHECK (sort_order >= 0),
    event_id       uuid,
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, school_year_id, id),
    FOREIGN KEY (tenant_id, school_year_id) REFERENCES school_years (tenant_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, school_year_id, event_id) REFERENCES events (tenant_id, school_year_id, id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX ranking_stages_tenant_year_name_ci_idx
    ON ranking_stages (tenant_id, school_year_id, lower(btrim(name)));

CREATE INDEX ranking_stages_tenant_year_order_idx
    ON ranking_stages (tenant_id, school_year_id, sort_order ASC, id ASC);

CREATE INDEX ranking_stages_tenant_event_idx
    ON ranking_stages (tenant_id, event_id)
    WHERE event_id IS NOT NULL;

GRANT SELECT, INSERT, UPDATE ON ranking_stages TO ce_app;

ALTER TABLE ranking_stages ENABLE ROW LEVEL SECURITY;
ALTER TABLE ranking_stages FORCE ROW LEVEL SECURITY;
CREATE POLICY ranking_stages_tenant_isolation ON ranking_stages
    TO ce_app
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE ranking_disciplines (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES organizations (id),
    stage_id    uuid NOT NULL,
    name        text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    description text CHECK (description IS NULL OR char_length(btrim(description)) BETWEEN 1 AND 500),
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, stage_id, id),
    FOREIGN KEY (tenant_id, stage_id) REFERENCES ranking_stages (tenant_id, id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX ranking_disciplines_tenant_stage_name_ci_idx
    ON ranking_disciplines (tenant_id, stage_id, lower(btrim(name)));

CREATE INDEX ranking_disciplines_tenant_stage_idx
    ON ranking_disciplines (tenant_id, stage_id, created_at ASC, id ASC);

GRANT SELECT, INSERT, UPDATE ON ranking_disciplines TO ce_app;

ALTER TABLE ranking_disciplines ENABLE ROW LEVEL SECURITY;
ALTER TABLE ranking_disciplines FORCE ROW LEVEL SECURITY;
CREATE POLICY ranking_disciplines_tenant_isolation ON ranking_disciplines
    TO ce_app
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE point_entries (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         uuid NOT NULL REFERENCES organizations (id),
    school_year_id    uuid NOT NULL,
    stage_id          uuid NOT NULL,
    discipline_id     uuid,
    course_id         uuid NOT NULL,
    points            integer NOT NULL CHECK (points <> 0),
    occurred_on       date NOT NULL,
    reason            text NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 1 AND 200),
    detail            text CHECK (detail IS NULL OR char_length(btrim(detail)) BETWEEN 1 AND 1000),
    recorded_by       uuid NOT NULL REFERENCES users (id),
    recorded_by_name  text NOT NULL CHECK (char_length(btrim(recorded_by_name)) BETWEEN 1 AND 200),
    reverses_entry_id uuid,
    created_at        timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, school_year_id, id),
    FOREIGN KEY (tenant_id, school_year_id) REFERENCES school_years (tenant_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, school_year_id, stage_id) REFERENCES ranking_stages (tenant_id, school_year_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, stage_id, discipline_id) REFERENCES ranking_disciplines (tenant_id, stage_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, school_year_id, course_id) REFERENCES courses (tenant_id, school_year_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, school_year_id, reverses_entry_id) REFERENCES point_entries (tenant_id, school_year_id, id) ON DELETE RESTRICT,
    CHECK (reverses_entry_id IS NULL OR reverses_entry_id <> id)
);

CREATE UNIQUE INDEX point_entries_reverses_uidx
    ON point_entries (tenant_id, reverses_entry_id)
    WHERE reverses_entry_id IS NOT NULL;

CREATE INDEX point_entries_tenant_year_course_idx
    ON point_entries (tenant_id, school_year_id, course_id, occurred_on ASC, created_at ASC, id ASC);

CREATE INDEX point_entries_tenant_year_created_idx
    ON point_entries (tenant_id, school_year_id, created_at DESC, id DESC);

-- Append-only ledger: ce_app cannot UPDATE or DELETE rows (#189 R3).
GRANT SELECT, INSERT ON point_entries TO ce_app;

ALTER TABLE point_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE point_entries FORCE ROW LEVEL SECURITY;
CREATE POLICY point_entries_tenant_isolation ON point_entries
    TO ce_app
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE point_entries;
DROP TABLE ranking_disciplines;
DROP TABLE ranking_stages;
DROP TABLE courses;
ALTER TABLE events DROP CONSTRAINT IF EXISTS events_tenant_year_id_key;
