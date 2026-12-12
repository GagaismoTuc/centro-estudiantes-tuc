-- +goose Up
-- Public portal identifier for /escuela/<slug> (ADR 0008). Managed via MIGRATE_DATABASE_URL only;
-- ce_app retains no UPDATE privilege so runtime tenants cannot hijack another school's URL.
ALTER TABLE organizations
    ADD COLUMN slug text NULL,
    ADD CONSTRAINT organizations_slug_format_check
        CHECK (slug IS NULL OR (char_length(slug) <= 64 AND slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'));

CREATE UNIQUE INDEX organizations_slug_key ON organizations (slug) WHERE slug IS NOT NULL;

-- +goose Down
DROP INDEX organizations_slug_key;
ALTER TABLE organizations
    DROP CONSTRAINT organizations_slug_format_check,
    DROP COLUMN slug;
