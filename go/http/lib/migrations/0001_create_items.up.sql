CREATE TABLE IF NOT EXISTS items (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT items_name_unique UNIQUE (name),
    CONSTRAINT items_name_length CHECK (char_length(name) BETWEEN 1 AND 120)
);
