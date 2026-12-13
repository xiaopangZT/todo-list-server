-- +goose Up
CREATE TABLE tags (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id    BIGINT UNSIGNED NOT NULL,
  name       VARCHAR(30) NOT NULL,
  name_key   VARCHAR(30) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL, -- lower-cased: unique per user, ignoring case
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_tags_user_name (user_id, name_key),
  UNIQUE KEY uq_tags_id_user (id, user_id),
  CONSTRAINT fk_tags_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

ALTER TABLE todos ADD UNIQUE KEY uq_todos_id_user (id, user_id);

-- The user_id column plus the composite foreign keys make the database itself
-- refuse a link between a todo and a tag that belong to different users.
CREATE TABLE todo_tags (
  todo_id BIGINT UNSIGNED NOT NULL,
  tag_id  BIGINT UNSIGNED NOT NULL,
  user_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (todo_id, tag_id),
  KEY idx_todo_tags_tag (tag_id),
  CONSTRAINT fk_todo_tags_todo FOREIGN KEY (todo_id, user_id) REFERENCES todos (id, user_id) ON DELETE CASCADE,
  CONSTRAINT fk_todo_tags_tag  FOREIGN KEY (tag_id, user_id)  REFERENCES tags (id, user_id)  ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE todo_tags;
ALTER TABLE todos DROP INDEX uq_todos_id_user;
DROP TABLE tags;
