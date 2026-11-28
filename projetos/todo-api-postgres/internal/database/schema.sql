-- Estrutura do banco, aplicada por database.Migrate toda vez que a API sobe.
-- O IF NOT EXISTS torna o script seguro para rodar mais de uma vez.
CREATE TABLE IF NOT EXISTS tasks (
    id         BIGINT      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title      TEXT        NOT NULL,
    done       BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
