-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION normalize_name_key(input text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT pg_catalog.translate(
        pg_catalog.lower(pg_catalog.btrim(normalize(input, NFC), E' \t\n\r\f\v')),
        'áàäâãéèëêíìïîóòöôõúùüûÁÀÄÂÃÉÈËÊÍÌÏÎÓÒÖÔÕÚÙÜÛ',
        'aaaaaeeeeiiiiooooouuuuaaaaaeeeeiiiiooooouuuu'
    );
$$;
-- +goose StatementEnd

ALTER TABLE contact_headings NO FORCE ROW LEVEL SECURITY;
ALTER TABLE finance_categories NO FORCE ROW LEVEL SECURITY;
-- +goose StatementBegin
DO $$
DECLARE
    heading_dups  int;
    heading_info  text;
    category_dups int;
    category_info text;
    parts         text[] := ARRAY[]::text[];
BEGIN
    SELECT
        count(*),
        string_agg(format('tenant %s: %s', tenant_id, names), '; ' ORDER BY tenant_id, norm_name)
    INTO heading_dups, heading_info
    FROM (
        SELECT
            tenant_id,
            normalize_name_key(name) AS norm_name,
            string_agg(quote_literal(name), ', ' ORDER BY name, id) AS names
        FROM contact_headings
        GROUP BY tenant_id, 2
        HAVING count(*) > 1
    ) d;

    IF heading_dups > 0 THEN
        parts := array_append(parts, format('contact_headings has %s duplicate group(s) (%s)', heading_dups, heading_info));
    END IF;

    SELECT
        count(*),
        string_agg(format('tenant %s (%s): %s', tenant_id, direction, names), '; ' ORDER BY tenant_id, direction, norm_name)
    INTO category_dups, category_info
    FROM (
        SELECT
            tenant_id,
            direction,
            normalize_name_key(name) AS norm_name,
            string_agg(quote_literal(name), ', ' ORDER BY name, id) AS names
        FROM finance_categories
        GROUP BY tenant_id, direction, 3
        HAVING count(*) > 1
    ) d;

    IF category_dups > 0 THEN
        parts := array_append(parts, format('finance_categories has %s duplicate group(s) (%s)', category_dups, category_info));
    END IF;

    IF array_length(parts, 1) > 0 THEN
        RAISE EXCEPTION 'cannot enforce accent-insensitive uniqueness: %; resolve or rename colliding names before re-running this migration (no rows were merged)',
            array_to_string(parts, '; ');
    END IF;
END
$$;
-- +goose StatementEnd
ALTER TABLE contact_headings FORCE ROW LEVEL SECURITY;
ALTER TABLE finance_categories FORCE ROW LEVEL SECURITY;

DROP INDEX IF EXISTS contact_headings_tenant_name_lower_idx;
CREATE UNIQUE INDEX IF NOT EXISTS contact_headings_tenant_name_normalized_idx
    ON contact_headings (tenant_id, normalize_name_key(name));

DROP INDEX IF EXISTS finance_categories_normalized_name;
CREATE UNIQUE INDEX IF NOT EXISTS finance_categories_normalized_name
    ON finance_categories (tenant_id, direction, normalize_name_key(name));

-- +goose Down
DROP INDEX IF EXISTS contact_headings_tenant_name_normalized_idx;
CREATE UNIQUE INDEX IF NOT EXISTS contact_headings_tenant_name_lower_idx
    ON contact_headings (tenant_id, lower(name));

DROP INDEX IF EXISTS finance_categories_normalized_name;
CREATE UNIQUE INDEX IF NOT EXISTS finance_categories_normalized_name
    ON finance_categories (tenant_id, direction, lower(btrim(name)));

DROP FUNCTION IF EXISTS normalize_name_key(text);
