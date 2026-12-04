-- Sites, locations and collectors, with the seed of site #1 and the built-in
-- collector (SPEC-001 §4.2, ADR-012). collector_enrollment follows in M5.
-- Grants come from the default privileges of 0001.

-- +migrate Up

CREATE TABLE onm.site (
  id         uuid PRIMARY KEY,
  slug       text NOT NULL CONSTRAINT ck_site__slug CHECK (slug ~ '^[a-z0-9-]{1,40}$'),
  name       text NOT NULL CONSTRAINT ck_site__name CHECK (char_length(name) <= 120),
  timezone   text NOT NULL DEFAULT 'UTC',
  address    text,
  attributes jsonb NOT NULL DEFAULT '{}',
  deleted_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ux_site__slug ON onm.site (slug) WHERE deleted_at IS NULL;
COMMENT ON TABLE onm.site IS 'Sites (SPEC-001 §4.2). v1 has one. Owner module: inventory.';
COMMENT ON COLUMN onm.site.slug IS 'Short name, unique among sites that are not deleted.';
COMMENT ON COLUMN onm.site.timezone IS 'IANA time zone name, used for schedules and reports.';
COMMENT ON COLUMN onm.site.attributes IS 'Extra attributes as a JSON object.';
COMMENT ON COLUMN onm.site.deleted_at IS 'Soft delete: set rows are hidden but referenced history stays valid.';
COMMENT ON COLUMN onm.site.updated_at IS 'Maintained by the repository; strictly increasing per row, so it serves as the row version.';

CREATE TABLE onm.location (
  id         uuid PRIMARY KEY,
  site_id    uuid NOT NULL CONSTRAINT fk_location__site_id REFERENCES onm.site (id) ON DELETE RESTRICT,
  parent_id  uuid CONSTRAINT fk_location__parent_id REFERENCES onm.location (id) ON DELETE RESTRICT,
  name       text NOT NULL,
  kind       text NOT NULL CONSTRAINT ck_location__kind CHECK (kind IN ('building', 'floor', 'room', 'rack', 'other')),
  deleted_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ux_location__site_parent_name
  ON onm.location (site_id, coalesce(parent_id, '00000000-0000-0000-0000-000000000000'::uuid), name)
  WHERE deleted_at IS NULL;
COMMENT ON TABLE onm.location IS 'Building, floor and rack tree inside a site (SPEC-001 §4.2). Owner module: inventory.';
COMMENT ON COLUMN onm.location.parent_id IS 'Parent location of the same site; the repository checks the site and rejects cycles.';
COMMENT ON COLUMN onm.location.deleted_at IS 'Soft delete.';
COMMENT ON COLUMN onm.location.updated_at IS 'Maintained by the repository; strictly increasing per row, so it serves as the row version.';

CREATE TABLE onm.collector (
  id               uuid PRIMARY KEY,
  num              smallint GENERATED ALWAYS AS IDENTITY (START WITH 2),
  site_id          uuid NOT NULL CONSTRAINT fk_collector__site_id REFERENCES onm.site (id) ON DELETE RESTRICT,
  name             text NOT NULL,
  kind             text NOT NULL CONSTRAINT ck_collector__kind CHECK (kind IN ('builtin', 'remote')),
  status           text NOT NULL CONSTRAINT ck_collector__status CHECK (status IN ('pending', 'online', 'offline', 'disabled', 'revoked')),
  version          text,
  cert_fingerprint bytea,
  enrolled_at      timestamptz,
  last_seen_at     timestamptz,
  buffered_backlog integer,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ux_collector__num ON onm.collector (num);
CREATE UNIQUE INDEX ux_collector__site_name ON onm.collector (site_id, name);
COMMENT ON TABLE onm.collector IS 'Collectors that produce observations (SPEC-001 §4.2, ADR-012). Owner module: collector.';
COMMENT ON COLUMN onm.collector.num IS 'Compact surrogate used in metric rows; assigned by the database and never reused. 1 is the built-in collector.';
COMMENT ON COLUMN onm.collector.version IS 'Collector build version.';
COMMENT ON COLUMN onm.collector.cert_fingerprint IS 'SHA-256 of the mTLS client certificate (M5).';
COMMENT ON COLUMN onm.collector.last_seen_at IS 'Last heartbeat.';
COMMENT ON COLUMN onm.collector.buffered_backlog IS 'Last reported size of the offline buffer.';

-- Seeds with fixed ids (inventory.DefaultSiteID, collector.BuiltinID), so that
-- repeating them changes nothing even after site #1 has been renamed.
INSERT INTO onm.site (id, slug, name)
VALUES ('00000000-0000-7000-8000-000000000001', 'default', 'Default site')
ON CONFLICT DO NOTHING;

INSERT INTO onm.collector (id, num, site_id, name, kind, status)
OVERRIDING SYSTEM VALUE
VALUES ('00000000-0000-7000-8000-000000000002', 1, '00000000-0000-7000-8000-000000000001', 'built-in', 'builtin', 'offline')
ON CONFLICT DO NOTHING;

-- +migrate Down

-- Dev/test only.
DROP TABLE onm.collector;
DROP TABLE onm.location;
DROP TABLE onm.site;
