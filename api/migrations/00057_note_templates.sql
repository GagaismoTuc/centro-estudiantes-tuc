-- +goose Up
CREATE TABLE note_templates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL CHECK (btrim(name) <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    docx bytea NOT NULL CHECK (octet_length(docx) BETWEEN 1 AND 10485760),
    uploaded_at timestamptz NOT NULL DEFAULT now(),
    uploaded_by uuid NOT NULL REFERENCES users (id),
    withdrawn_at timestamptz,
    withdrawn_by uuid REFERENCES users (id),
    CHECK ((withdrawn_at IS NULL) = (withdrawn_by IS NULL)),
    UNIQUE (tenant_id, id)
);

GRANT SELECT ON note_templates TO ce_app;
GRANT INSERT (tenant_id, name, docx, uploaded_by) ON note_templates TO ce_app;
GRANT UPDATE (docx, uploaded_at, uploaded_by, withdrawn_at, withdrawn_by) ON note_templates TO ce_app;

ALTER TABLE note_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE note_templates FORCE ROW LEVEL SECURITY;
CREATE POLICY note_templates_read ON note_templates FOR SELECT TO ce_app
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);
CREATE POLICY note_templates_upload ON note_templates FOR INSERT TO ce_app
    WITH CHECK (
        tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
        AND EXISTS (
            SELECT 1 FROM memberships m
            WHERE m.tenant_id = note_templates.tenant_id AND m.user_id = note_templates.uploaded_by
        )
    );
CREATE POLICY note_templates_manage ON note_templates FOR UPDATE TO ce_app
    USING (
        tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
        AND withdrawn_at IS NULL
    )
    WITH CHECK (
        tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
        AND EXISTS (
            SELECT 1 FROM memberships m
            WHERE m.tenant_id = note_templates.tenant_id
              AND m.user_id = coalesce(note_templates.withdrawn_by, note_templates.uploaded_by)
        )
    );

-- +goose StatementBegin
CREATE FUNCTION reject_note_template_replacement_on_withdrawal() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'Cannot replace a template during withdrawal' USING ERRCODE = '42501';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER note_templates_separate_withdrawal
    BEFORE UPDATE OF docx, uploaded_at, uploaded_by ON note_templates
    FOR EACH ROW WHEN (NEW.withdrawn_at IS NOT NULL)
    EXECUTE FUNCTION reject_note_template_replacement_on_withdrawal();

ALTER TABLE issued_notes
    ADD COLUMN own_template_id uuid,
    ADD CONSTRAINT issued_notes_own_template_fk
        FOREIGN KEY (tenant_id, own_template_id) REFERENCES note_templates (tenant_id, id),
    ADD CONSTRAINT issued_notes_template_match
        CHECK (own_template_id IS NULL OR template_id = own_template_id::text);

-- +goose Down
ALTER TABLE issued_notes DROP COLUMN own_template_id;
DROP TABLE note_templates;
DROP FUNCTION reject_note_template_replacement_on_withdrawal();
