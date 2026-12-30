-- Antivírus: situação de cada arquivo guardado e do serviço.
ALTER TABLE arquivos
  ADD verificado_em timestamptz, -- vazio: guardado antes do antivírus e ainda não verificado
  ADD ameaca text NOT NULL DEFAULT '' CHECK (length(ameaca) <= 200);
ALTER TABLE marca ADD verificada_em timestamptz;
CREATE TABLE antivirus (
  unica boolean PRIMARY KEY DEFAULT true CHECK (unica),
  conferido_em timestamptz,
  versao text NOT NULL DEFAULT '',
  assinaturas_em timestamptz,
  falhou_em timestamptz, -- vazio quando a última conferência deu certo
  falha text NOT NULL DEFAULT ''
);
INSERT INTO antivirus DEFAULT VALUES;
INSERT INTO tarefas VALUES ('antivirus', '2000-01-01');
GRANT SELECT, UPDATE ON antivirus TO pct_app;
