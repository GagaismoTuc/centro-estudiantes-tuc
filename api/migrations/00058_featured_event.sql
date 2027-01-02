-- +goose Up
ALTER TABLE events
    ADD COLUMN featured boolean NOT NULL DEFAULT false,
    ADD COLUMN sport text,
    ADD CONSTRAINT events_sport_check
        CHECK (sport IS NULL OR (category = 'deportiva' AND sport = 'football'));

CREATE UNIQUE INDEX events_tenant_year_featured_uidx
    ON events (tenant_id, school_year_id) WHERE featured;

-- +goose Down
DROP INDEX events_tenant_year_featured_uidx;
ALTER TABLE events
    DROP COLUMN sport,
    DROP COLUMN featured;
