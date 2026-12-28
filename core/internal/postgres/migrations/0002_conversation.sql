CREATE TABLE messages (
  id uuid PRIMARY KEY,
  position bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
  reply_to uuid REFERENCES messages (id) ON DELETE CASCADE,
  at timestamptz NOT NULL,
  author text NOT NULL CHECK (author IN ('owner', 'assistant')),
  text text NOT NULL,
  situation text NOT NULL,
  reason text NOT NULL,
  card jsonb NOT NULL
);

CREATE INDEX messages_reply_to ON messages (reply_to);

CREATE TABLE pending (
  only_one boolean PRIMARY KEY DEFAULT true CHECK (only_one),
  id uuid NOT NULL,
  expires_at timestamptz NOT NULL,
  content jsonb NOT NULL
);

CREATE TABLE learned_phrases (
  id uuid PRIMARY KEY,
  phrase text NOT NULL UNIQUE,
  request text NOT NULL,
  learned_at timestamptz NOT NULL
);

CREATE TABLE actions (
  id uuid PRIMARY KEY,
  at timestamptz NOT NULL,
  service text NOT NULL,
  skill text NOT NULL,
  values jsonb NOT NULL,
  outcome text NOT NULL,
  can_undo boolean NOT NULL,
  undone_at timestamptz
);

CREATE INDEX actions_at ON actions (at DESC);
