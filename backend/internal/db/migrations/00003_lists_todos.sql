-- +goose Up
CREATE TABLE lists (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id    BIGINT UNSIGNED NOT NULL,
  name       VARCHAR(50) NOT NULL,
  name_key   VARCHAR(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL, -- lower-cased: names are unique per user, ignoring case
  is_inbox   BOOLEAN NOT NULL DEFAULT FALSE,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_lists_user_name (user_id, name_key),
  CONSTRAINT fk_lists_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Users that registered before lists existed get their inbox now.
INSERT INTO lists (user_id, name, name_key, is_inbox, created_at)
SELECT id, '收件箱', '收件箱', TRUE, UTC_TIMESTAMP(6) FROM users;

-- The todos table is created here because deleting a list must cascade to its
-- todos; the todo endpoints themselves arrive in a later change.
CREATE TABLE todos (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id    BIGINT UNSIGNED NOT NULL,
  list_id    BIGINT UNSIGNED NOT NULL,
  title      VARCHAR(200) NOT NULL,
  notes      TEXT NOT NULL,
  done       BOOLEAN NOT NULL DEFAULT FALSE,
  due_at     DATETIME(6) NULL,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (id),
  KEY idx_todos_user_list (user_id, list_id),
  CONSTRAINT fk_todos_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
  CONSTRAINT fk_todos_list FOREIGN KEY (list_id) REFERENCES lists (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE todos;
DROP TABLE lists;
