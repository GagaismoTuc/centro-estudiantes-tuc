-- +goose Up
CREATE TABLE school_portal_settings (
    tenant_id uuid PRIMARY KEY REFERENCES organizations (id),
    public_accountability_enabled boolean NOT NULL DEFAULT false
);

ALTER TABLE school_portal_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE school_portal_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY school_portal_settings_tenant_isolation ON school_portal_settings
    TO ce_app
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

GRANT SELECT, INSERT, UPDATE (public_accountability_enabled) ON school_portal_settings TO ce_app;

ALTER TABLE finance_accountability_reports ADD COLUMN public_visible boolean NOT NULL DEFAULT false;
GRANT UPDATE (public_visible) ON finance_accountability_reports TO ce_app;

-- +goose Down
REVOKE UPDATE (public_visible) ON finance_accountability_reports FROM ce_app;
ALTER TABLE finance_accountability_reports DROP COLUMN public_visible;
DROP TABLE school_portal_settings;
