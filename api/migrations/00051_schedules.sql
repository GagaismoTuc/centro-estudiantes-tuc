-- +goose Up
CREATE TABLE schedule_blocks (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        uuid NOT NULL REFERENCES organizations (id),
    school_year_id   uuid NOT NULL,
    event_id         uuid NOT NULL,
    day              date NOT NULL,
    start_time       time NOT NULL,
    end_time         time,
    shift            text CHECK (shift IS NULL OR shift IN ('morning', 'afternoon')),
    title            text NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 200),
    stage_id         uuid,
    discipline_id    uuid,
    participant_mode text NOT NULL CHECK (participant_mode IN ('all', 'courses')),
    space            text NOT NULL DEFAULT '' CHECK (char_length(btrim(space)) <= 200),
    status           text NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'in_progress', 'finished', 'rescheduled')),
    points_at_stake  integer CHECK (points_at_stake IS NULL OR points_at_stake > 0),
    status_note      text CHECK (status_note IS NULL OR char_length(btrim(status_note)) BETWEEN 1 AND 500),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, school_year_id, id),
    FOREIGN KEY (tenant_id, school_year_id) REFERENCES school_years (tenant_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, school_year_id, event_id) REFERENCES events (tenant_id, school_year_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, school_year_id, stage_id) REFERENCES ranking_stages (tenant_id, school_year_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, stage_id, discipline_id) REFERENCES ranking_disciplines (tenant_id, stage_id, id) ON DELETE RESTRICT,
    CHECK (end_time IS NULL OR end_time >= start_time),
    CHECK (discipline_id IS NULL OR stage_id IS NOT NULL)
);

CREATE INDEX schedule_blocks_tenant_event_day_time_idx
    ON schedule_blocks (tenant_id, event_id, day ASC, start_time ASC, created_at ASC, id ASC);

CREATE INDEX schedule_blocks_tenant_space_idx
    ON schedule_blocks (tenant_id, lower(space), space)
    WHERE space <> '';

GRANT SELECT, INSERT, UPDATE, DELETE ON schedule_blocks TO ce_app;

ALTER TABLE schedule_blocks ENABLE ROW LEVEL SECURITY;
ALTER TABLE schedule_blocks FORCE ROW LEVEL SECURITY;
CREATE POLICY schedule_blocks_tenant_isolation ON schedule_blocks
    TO ce_app
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE schedule_block_courses (
    tenant_id      uuid NOT NULL REFERENCES organizations (id),
    school_year_id uuid NOT NULL,
    block_id       uuid NOT NULL,
    course_id      uuid NOT NULL,
    PRIMARY KEY (tenant_id, block_id, course_id),
    FOREIGN KEY (tenant_id, school_year_id, block_id) REFERENCES schedule_blocks (tenant_id, school_year_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, school_year_id, course_id) REFERENCES courses (tenant_id, school_year_id, id) ON DELETE RESTRICT
);

CREATE INDEX schedule_block_courses_tenant_course_idx
    ON schedule_block_courses (tenant_id, course_id);

GRANT SELECT, INSERT, DELETE ON schedule_block_courses TO ce_app;

ALTER TABLE schedule_block_courses ENABLE ROW LEVEL SECURITY;
ALTER TABLE schedule_block_courses FORCE ROW LEVEL SECURITY;
CREATE POLICY schedule_block_courses_tenant_isolation ON schedule_block_courses
    TO ce_app
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE schedule_block_courses;
DROP TABLE schedule_blocks;
