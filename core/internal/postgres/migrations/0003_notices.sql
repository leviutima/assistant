CREATE TABLE notices (
  id uuid PRIMARY KEY,
  service text NOT NULL REFERENCES services (name) ON DELETE CASCADE,
  rule text NOT NULL,
  label text NOT NULL,
  since timestamptz NOT NULL,
  raised_at timestamptz NOT NULL,
  cleared_at timestamptz,
  peak double precision NOT NULL
);

CREATE UNIQUE INDEX notices_open ON notices (service, rule, label) WHERE cleared_at IS NULL;
CREATE INDEX notices_raised_at ON notices (raised_at DESC);

CREATE TABLE announcements (
  id uuid PRIMARY KEY,
  notice_id uuid NOT NULL REFERENCES notices (id) ON DELETE CASCADE,
  opening boolean NOT NULL,
  service text NOT NULL,
  situation text NOT NULL,
  values jsonb NOT NULL,
  reason text NOT NULL,
  priority integer NOT NULL,
  due_at timestamptz NOT NULL,
  text text NOT NULL,
  said_at timestamptz,
  pushed_at timestamptz
);

CREATE INDEX announcements_notice ON announcements (notice_id);
CREATE INDEX announcements_unfinished ON announcements (due_at) WHERE pushed_at IS NULL;

CREATE TABLE accepted_levels (
  id uuid PRIMARY KEY,
  service text NOT NULL REFERENCES services (name) ON DELETE CASCADE,
  measure text NOT NULL,
  label text NOT NULL,
  up_to double precision NOT NULL,
  accepted_at timestamptz NOT NULL,
  UNIQUE (service, measure, label)
);
