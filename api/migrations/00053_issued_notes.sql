-- +goose Up
CREATE TABLE issued_notes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES organizations (id),
    template_id text NOT NULL CHECK (template_id <> ''),
    number integer NOT NULL CHECK (number > 0),
    year integer NOT NULL,
    issued_on date NOT NULL CHECK (year = extract(year FROM issued_on)),
    recipient text NOT NULL CHECK (char_length(recipient) BETWEEN 1 AND 200),
    subject text NOT NULL CHECK (char_length(subject) BETWEEN 1 AND 200),
    issued_by uuid NOT NULL REFERENCES users (id),
    docx bytea NOT NULL CHECK (octet_length(docx) > 0),
    UNIQUE (tenant_id, year, number)
);

GRANT SELECT, INSERT ON issued_notes TO ce_app;
ALTER TABLE issued_notes ENABLE ROW LEVEL SECURITY;
ALTER TABLE issued_notes FORCE ROW LEVEL SECURITY;
CREATE POLICY issued_notes_tenant_isolation ON issued_notes TO ce_app
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (
        tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
        AND EXISTS (
            SELECT 1 FROM memberships m
            WHERE m.tenant_id = issued_notes.tenant_id AND m.user_id = issued_notes.issued_by
        )
    );

-- +goose Down
DROP TABLE issued_notes;
