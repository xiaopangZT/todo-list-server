-- +goose Up
-- Baseline: pin the database default character set so every table created by
-- later migrations is utf8mb4 even if the database was created with other defaults.
ALTER DATABASE CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;

-- +goose Down
-- Nothing to undo: the character set is a database default, not a schema object.
SELECT 1;
