-- +goose Up
CREATE TABLE users (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  username      VARCHAR(32)  NOT NULL,                     -- as typed at registration
  username_key  VARCHAR(32)  CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL, -- lower-cased: case-insensitive uniqueness
  password_hash VARCHAR(255) CHARACTER SET ascii NOT NULL, -- Argon2id, PHC string format
  created_at    DATETIME(6)  NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_users_username_key (username_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sessions (
  token_hash   BINARY(32)      NOT NULL,                   -- SHA-256 of the cookie value; the raw token is never stored
  user_id      BIGINT UNSIGNED NOT NULL,
  created_at   DATETIME(6)     NOT NULL,                   -- absolute expiry counts from here
  last_seen_at DATETIME(6)     NOT NULL,                   -- idle expiry counts from here
  PRIMARY KEY (token_hash),
  KEY idx_sessions_user_id (user_id),
  CONSTRAINT fk_sessions_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE sessions;
DROP TABLE users;
