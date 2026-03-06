-- +goose Up
CREATE TABLE IF NOT EXISTS organization_types (
  id BIGSERIAL PRIMARY KEY,
  psp_type_id INTEGER NOT NULL UNIQUE,
  parent_psp_type_id INTEGER,
  name_cs TEXT NOT NULL,
  name_en TEXT,
  general_type_key TEXT,
  priority INTEGER,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id)
);

CREATE TABLE IF NOT EXISTS organizations (
  id BIGSERIAL PRIMARY KEY,
  psp_org_id INTEGER NOT NULL UNIQUE,
  parent_psp_org_id INTEGER,
  organization_type_id BIGINT REFERENCES organization_types(id) ON DELETE SET NULL,
  term_number INTEGER,
  abbreviation TEXT,
  name_cs TEXT NOT NULL,
  name_en TEXT,
  start_date DATE,
  end_date DATE,
  priority INTEGER,
  is_base_membership_only BOOLEAN NOT NULL DEFAULT FALSE,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id)
);

CREATE TABLE IF NOT EXISTS organization_functions (
  id BIGSERIAL PRIMARY KEY,
  psp_function_id INTEGER NOT NULL UNIQUE,
  organization_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  psp_function_type_id INTEGER,
  function_type_name_cs TEXT,
  function_type_name_en TEXT,
  function_name_cs TEXT,
  general_function_key TEXT,
  priority INTEGER,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id)
);

CREATE TABLE IF NOT EXISTS member_organization_memberships (
  id BIGSERIAL PRIMARY KEY,
  dedupe_key TEXT NOT NULL UNIQUE,
  member_id BIGINT NOT NULL REFERENCES members(id) ON DELETE CASCADE,
  organization_id BIGINT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  valid_from DATE,
  valid_to DATE,
  mandate_from DATE,
  mandate_to DATE,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id)
);

CREATE TABLE IF NOT EXISTS member_organization_functions (
  id BIGSERIAL PRIMARY KEY,
  dedupe_key TEXT NOT NULL UNIQUE,
  member_id BIGINT NOT NULL REFERENCES members(id) ON DELETE CASCADE,
  organization_function_id BIGINT NOT NULL REFERENCES organization_functions(id) ON DELETE CASCADE,
  valid_from DATE,
  valid_to DATE,
  mandate_from DATE,
  mandate_to DATE,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id)
);

CREATE INDEX IF NOT EXISTS idx_organizations_term_number ON organizations(term_number);
CREATE INDEX IF NOT EXISTS idx_organizations_type ON organizations(organization_type_id);
CREATE INDEX IF NOT EXISTS idx_org_functions_org ON organization_functions(organization_id);
CREATE INDEX IF NOT EXISTS idx_member_org_memberships_member ON member_organization_memberships(member_id);
CREATE INDEX IF NOT EXISTS idx_member_org_memberships_org ON member_organization_memberships(organization_id);
CREATE INDEX IF NOT EXISTS idx_member_org_functions_member ON member_organization_functions(member_id);
CREATE INDEX IF NOT EXISTS idx_member_org_functions_function ON member_organization_functions(organization_function_id);

-- +goose Down
DROP TABLE IF EXISTS member_organization_functions;
DROP TABLE IF EXISTS member_organization_memberships;
DROP TABLE IF EXISTS organization_functions;
DROP TABLE IF EXISTS organizations;
DROP TABLE IF EXISTS organization_types;
