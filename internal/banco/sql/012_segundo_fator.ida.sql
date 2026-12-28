-- Segundo fator dos usuários locais, que entram com senha do PCT. A root não usa, por decisão do dono do projeto.
-- "novo" é o segredo que ainda espera o primeiro código certo.
CREATE TABLE segundo_fator (
  conta_id bigint PRIMARY KEY REFERENCES contas ON DELETE CASCADE,
  segredo bytea,
  novo bytea,
  ultimo_passo bigint NOT NULL DEFAULT 0,
  ativado_em timestamptz,
  CHECK (segredo IS NOT NULL OR novo IS NOT NULL),
  CHECK ((segredo IS NULL) = (ativado_em IS NULL))
);
CREATE TABLE codigos_recuperacao (
  conta_id bigint NOT NULL REFERENCES segundo_fator ON DELETE CASCADE,
  codigo bytea NOT NULL CHECK (length(codigo) = 32),
  usado_em timestamptz,
  PRIMARY KEY (conta_id, codigo)
);
-- As sessões já abertas ficam em false: o usuário local passa a precisar do código. A root e quem entra pela Microsoft não dependem disto.
ALTER TABLE sessoes ADD segundo_fator boolean NOT NULL DEFAULT false;
GRANT SELECT, INSERT, UPDATE, DELETE ON segundo_fator, codigos_recuperacao TO pct_app;
