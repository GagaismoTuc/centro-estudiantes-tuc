-- +goose Up
CREATE TABLE student_center_names (
    tenant_id uuid PRIMARY KEY REFERENCES organizations (id),
    name text NOT NULL CHECK (
        char_length(btrim(name,
            E'\t\n\u000B\f\r \u0085\u00A0\u1680\u2000\u2001\u2002\u2003\u2004\u2005' ||
            E'\u2006\u2007\u2008\u2009\u200A\u2028\u2029\u202F\u205F\u3000'
        )) BETWEEN 1 AND 120
    ),
    updated_by uuid NOT NULL REFERENCES users (id),
    updated_at timestamptz NOT NULL DEFAULT now()
);

GRANT SELECT, INSERT, UPDATE ON student_center_names TO ce_app;
ALTER TABLE student_center_names ENABLE ROW LEVEL SECURITY;
ALTER TABLE student_center_names FORCE ROW LEVEL SECURITY;
CREATE POLICY student_center_names_tenant_isolation ON student_center_names TO ce_app
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (
        tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
        AND EXISTS (
            SELECT 1 FROM memberships m
            WHERE m.tenant_id = student_center_names.tenant_id AND m.user_id = student_center_names.updated_by
        )
    );

-- +goose Down
DROP TABLE student_center_names;
