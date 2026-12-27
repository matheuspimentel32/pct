-- Login corporativo, sincronização com o diretório e ausências.
CREATE TABLE sso_config (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  estado text NOT NULL CHECK (estado IN ('rascunho','ativa','substituida')),
  locatario uuid NOT NULL,
  cliente uuid NOT NULL,
  segredo bytea NOT NULL, -- cifrado pela aplicação, com chave fora do banco
  vence date NOT NULL,
  testada_em timestamptz,
  ativada_em timestamptz,
  versao int NOT NULL DEFAULT 1,
  conta_id bigint NOT NULL REFERENCES contas,
  criada_em timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX sso_config_estado ON sso_config (estado) WHERE estado <> 'substituida';
CREATE TABLE sso_grupos (
  config_id bigint NOT NULL REFERENCES sso_config ON DELETE CASCADE,
  grupo text NOT NULL REFERENCES grupos CHECK (grupo <> 'emergencia'),
  entra_id uuid NOT NULL,
  PRIMARY KEY (config_id, grupo),
  UNIQUE (config_id, entra_id)
);

CREATE TABLE sincronizacoes (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  quando timestamptz NOT NULL,
  resultado text NOT NULL CHECK (resultado IN ('ok','falha','recusada')),
  encontradas int NOT NULL DEFAULT 0,
  criadas int NOT NULL DEFAULT 0,
  sumidas int NOT NULL DEFAULT 0,
  conta_id bigint REFERENCES contas
);

-- Férias e licenças: só o período, nunca o motivo.
CREATE TABLE ausencias (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  pessoa_id bigint NOT NULL REFERENCES pessoas,
  inicio date NOT NULL,
  fim date NOT NULL,
  conta_id bigint NOT NULL REFERENCES contas,
  CHECK (fim >= inicio AND fim - inicio <= 1100)
);
CREATE INDEX ausencias_pessoa ON ausencias (pessoa_id, inicio);
CREATE TRIGGER ausencias_propria BEFORE INSERT OR UPDATE ON ausencias
  FOR EACH ROW EXECUTE FUNCTION recusar_decisao_propria('conta_id');

GRANT SELECT, INSERT, UPDATE, DELETE ON sso_config, sso_grupos TO pct_app;
GRANT SELECT, INSERT ON sincronizacoes TO pct_app;
GRANT SELECT, INSERT, DELETE ON ausencias TO pct_app;
