CREATE TABLE services (
  name text PRIMARY KEY,
  definition jsonb NOT NULL,
  registered_at timestamptz NOT NULL,
  last_seen_at timestamptz NOT NULL
);

CREATE TABLE events (
  service text NOT NULL REFERENCES services (name),
  id text NOT NULL,
  type text NOT NULL,
  at timestamptz NOT NULL,
  data jsonb NOT NULL,
  received_at timestamptz NOT NULL,
  PRIMARY KEY (service, id)
);

CREATE INDEX events_at ON events (at DESC, service, id);
CREATE INDEX events_type ON events (service, type, at DESC);

CREATE TABLE measurements (
  service text NOT NULL REFERENCES services (name),
  name text NOT NULL,
  label text NOT NULL,
  at timestamptz NOT NULL,
  value double precision NOT NULL,
  PRIMARY KEY (service, name, label, at)
);

CREATE INDEX measurements_at ON measurements USING brin (at);

CREATE TABLE measurement_hours (
  service text NOT NULL REFERENCES services (name),
  name text NOT NULL,
  label text NOT NULL,
  hour timestamptz NOT NULL,
  samples integer NOT NULL,
  minimum double precision NOT NULL,
  median double precision NOT NULL,
  maximum double precision NOT NULL,
  PRIMARY KEY (service, name, label, hour)
);
