-- Avisos por e-mail, tarefas em segundo plano e identidade visual.
ALTER TABLE configuracao DROP CONSTRAINT configuracao_janela_renovacao_check;
ALTER TABLE configuracao ADD CONSTRAINT configuracao_janela_renovacao_check CHECK (janela_renovacao BETWEEN 0 AND 180), -- zero desativa a renovação antecipada
  ADD avisos_ativos boolean NOT NULL DEFAULT false,
  ADD avisos_remetente text NOT NULL DEFAULT '' CHECK (length(avisos_remetente) <= 254),
  ADD avisos_prazo int NOT NULL DEFAULT 7 CHECK (avisos_prazo BETWEEN 0 AND 29),
  ADD avisos_idioma text NOT NULL DEFAULT 'pt-BR' CHECK (avisos_idioma IN ('pt-BR','en-US')),
  ADD CONSTRAINT avisos_com_remetente CHECK (NOT avisos_ativos OR avisos_remetente <> '');

-- Um aviso de cada tipo por pessoa, treinamento e renovação.
CREATE TABLE avisos (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  pessoa_id bigint NOT NULL REFERENCES pessoas,
  treino_id bigint NOT NULL REFERENCES treinos,
  tipo text NOT NULL CHECK (tipo IN ('venceu','validade','prazo')),
  base bigint NOT NULL DEFAULT 0, -- última conclusão, ou zero
  estado text NOT NULL DEFAULT 'pendente' CHECK (estado IN ('pendente','enviado','falhou','dispensado')),
  tentativas int NOT NULL DEFAULT 0,
  proxima_em timestamptz NOT NULL,
  criado_em timestamptz NOT NULL,
  enviado_em timestamptz,
  UNIQUE (pessoa_id, treino_id, tipo, base)
);
CREATE INDEX avisos_pendentes ON avisos (proxima_em) WHERE estado = 'pendente';

-- Quando cada tarefa foi tentada, para duas instâncias não repetirem o trabalho.
CREATE TABLE tarefas (
  nome text PRIMARY KEY,
  tentada_em timestamptz NOT NULL
);
INSERT INTO tarefas VALUES ('sincronizar', '2000-01-01');

CREATE TABLE marca (
  unica boolean PRIMARY KEY DEFAULT true CHECK (unica),
  nome text NOT NULL CHECK (length(nome) BETWEEN 1 AND 80),
  sozinha boolean NOT NULL DEFAULT false,
  imagem bytea NOT NULL CHECK (length(imagem) <= 8388608), -- sempre PNG, gerado pelo próprio sistema
  versao bigint NOT NULL DEFAULT 1
);

GRANT SELECT, INSERT, UPDATE ON avisos TO pct_app;
GRANT SELECT, UPDATE ON tarefas TO pct_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON marca TO pct_app;
