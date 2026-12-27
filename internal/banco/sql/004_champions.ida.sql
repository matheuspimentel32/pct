-- Security Champions: regras, reportes, campanhas, pontos, contestações e semestres.
ALTER TABLE configuracao
  ADD pontos_treino int NOT NULL DEFAULT 10 CHECK (pontos_treino BETWEEN -1000 AND 1000),
  ADD pontos_questionario int NOT NULL DEFAULT 10 CHECK (pontos_questionario BETWEEN -1000 AND 1000),
  ADD pontos_reportou int NOT NULL DEFAULT 15 CHECK (pontos_reportou BETWEEN -1000 AND 1000),
  ADD pontos_ignorou int NOT NULL DEFAULT 5 CHECK (pontos_ignorou BETWEEN -1000 AND 1000),
  ADD pontos_clicou int NOT NULL DEFAULT 0 CHECK (pontos_clicou BETWEEN -1000 AND 1000),
  ADD pontos_informou int NOT NULL DEFAULT 0 CHECK (pontos_informou BETWEEN -1000 AND 1000),
  ADD prazo_contestar int NOT NULL DEFAULT 15 CHECK (prazo_contestar BETWEEN 1 AND 90),
  ADD ranking_completo boolean NOT NULL DEFAULT false;

CREATE TABLE tipos_reporte (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  nome text NOT NULL CHECK (length(nome) BETWEEN 1 AND 120),
  nome_en text NOT NULL DEFAULT '' CHECK (length(nome_en) <= 120),
  pontos int NOT NULL CHECK (pontos BETWEEN 0 AND 1000),
  teto int CHECK (teto BETWEEN 0 AND 10000), -- pontos por pessoa e por mês; vazio é sem limite
  especificar boolean NOT NULL DEFAULT false, -- exige dizer qual é
  ativo boolean NOT NULL DEFAULT true
);
CREATE UNIQUE INDEX tipos_reporte_nome ON tipos_reporte (lower(nome));
INSERT INTO tipos_reporte (nome, nome_en, pontos, teto, especificar) VALUES
  ('Phishing por e-mail', 'Email phishing', 5, 25, false),
  ('Phishing por telefone (vishing)', 'Phone phishing (vishing)', 5, 25, false),
  ('Phishing por SMS ou mensagem (smishing)', 'SMS or message phishing (smishing)', 5, 25, false),
  ('Vulnerabilidade em sistema', 'System vulnerability', 20, NULL, false),
  ('Acesso indevido', 'Unauthorized access', 15, NULL, false),
  ('Permissão excessiva', 'Excessive permission', 10, NULL, false),
  ('Vazamento ou exposição de dados', 'Data leak or exposure', 20, NULL, false),
  ('Envio de informação ao destinatário errado', 'Information sent to the wrong recipient', 10, NULL, false),
  ('Perda ou roubo de equipamento', 'Lost or stolen equipment', 10, NULL, false),
  ('Malware ou comportamento suspeito no computador', 'Malware or suspicious computer behavior', 15, NULL, false),
  ('Senha ou credencial exposta', 'Exposed password or credential', 15, NULL, false),
  ('Compartilhamento de senha', 'Password sharing', 10, NULL, false),
  ('Software não autorizado', 'Unauthorized software', 10, NULL, false),
  ('Uso não autorizado de ferramenta de IA', 'Unauthorized use of an AI tool', 10, NULL, false),
  ('Dispositivo desconhecido (USB, rede)', 'Unknown device (USB, network)', 10, NULL, false),
  ('Acesso físico indevido', 'Unauthorized physical access', 10, NULL, false),
  ('Documento sensível exposto (mesa, impressora, tela)', 'Sensitive document exposed (desk, printer, screen)', 10, NULL, false),
  ('Golpe ou engenharia social presencial', 'In-person scam or social engineering', 10, NULL, false),
  ('Fornecedor ou terceiro suspeito', 'Suspicious supplier or third party', 10, NULL, false),
  ('Outros', 'Other', 10, NULL, true);

CREATE TABLE reportes (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  pessoa_id bigint NOT NULL REFERENCES pessoas,
  registrado_por bigint REFERENCES contas, -- só quando um administrador registra em nome da pessoa
  tipo_id bigint NOT NULL REFERENCES tipos_reporte,
  outro text NOT NULL DEFAULT '' CHECK (length(outro) <= 200),
  ocorrido date NOT NULL,
  descricao text NOT NULL CHECK (length(descricao) BETWEEN 1 AND 5000),
  anexo_id bigint REFERENCES arquivos,
  estado text NOT NULL DEFAULT 'novo' CHECK (estado IN ('novo','em_analise','validado','recusado','duplicado')),
  resposta text NOT NULL DEFAULT '' CHECK (length(resposta) <= 2000),
  decidido_por bigint REFERENCES contas,
  decidido_em timestamptz,
  versao int NOT NULL DEFAULT 1,
  criado_em timestamptz NOT NULL,
  CHECK ((estado = 'novo') = (decidido_por IS NULL)),
  CHECK (estado NOT IN ('recusado','duplicado') OR resposta <> '')
);
CREATE INDEX reportes_pessoa ON reportes (pessoa_id, id DESC);
CREATE TRIGGER reportes_propria BEFORE INSERT OR UPDATE ON reportes
  FOR EACH ROW EXECUTE FUNCTION recusar_decisao_propria('decidido_por');

CREATE TABLE campanhas (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  nome text NOT NULL CHECK (length(nome) BETWEEN 1 AND 200),
  data date NOT NULL,
  conta_id bigint NOT NULL REFERENCES contas,
  criada_em timestamptz NOT NULL DEFAULT now()
);
-- Resultado trocado continua guardado, marcado como substituído.
CREATE TABLE resultados (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  campanha_id bigint NOT NULL REFERENCES campanhas,
  pessoa_id bigint NOT NULL REFERENCES pessoas,
  resultado text NOT NULL CHECK (resultado IN ('reportou','ignorou','clicou','informou')),
  origem text NOT NULL CHECK (origem IN ('manual','csv')),
  justificativa text NOT NULL DEFAULT '' CHECK (length(justificativa) <= 500),
  conta_id bigint NOT NULL REFERENCES contas,
  criado_em timestamptz NOT NULL,
  substituido_em timestamptz
);
CREATE UNIQUE INDEX resultados_atual ON resultados (campanha_id, pessoa_id) WHERE substituido_em IS NULL;
CREATE TRIGGER resultados_propria BEFORE INSERT ON resultados
  FOR EACH ROW EXECUTE FUNCTION recusar_decisao_propria('conta_id');

ALTER TABLE importacoes ALTER treino_id DROP NOT NULL, ADD campanha_id bigint REFERENCES campanhas,
  DROP CONSTRAINT importacoes_tipo_check, ADD CONSTRAINT importacoes_tipo_check CHECK (tipo IN ('teams','notas','phishing')),
  ADD CONSTRAINT importacoes_dono CHECK ((tipo = 'phishing') = (campanha_id IS NOT NULL) AND (tipo = 'phishing') = (treino_id IS NULL));

CREATE TABLE semestres (
  ano int NOT NULL CHECK (ano BETWEEN 1950 AND 2200),
  sem int NOT NULL CHECK (sem IN (1,2)),
  encerrado_em timestamptz NOT NULL,
  conta_id bigint NOT NULL REFERENCES contas,
  PRIMARY KEY (ano, sem)
);
-- Resultado fixado no encerramento. Mês zero é o semestre inteiro.
CREATE TABLE semestre_ranking (
  ano int NOT NULL,
  sem int NOT NULL,
  mes int NOT NULL CHECK (mes BETWEEN 0 AND 12),
  pessoa_id bigint NOT NULL REFERENCES pessoas,
  posicao int NOT NULL,
  pontos bigint NOT NULL,
  PRIMARY KEY (ano, sem, mes, pessoa_id),
  FOREIGN KEY (ano, sem) REFERENCES semestres
);

CREATE TABLE contestacoes (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  pessoa_id bigint NOT NULL REFERENCES pessoas,
  lancamento_id bigint, -- vazio: a pessoa diz que faltou registrar
  fato date NOT NULL,
  motivo text NOT NULL CHECK (length(motivo) BETWEEN 1 AND 2000),
  estado text NOT NULL DEFAULT 'aberta' CHECK (estado IN ('aberta','aceita','recusada')),
  resposta text NOT NULL DEFAULT '' CHECK (length(resposta) <= 2000),
  decidida_por bigint REFERENCES contas,
  decidida_em timestamptz,
  criada_em timestamptz NOT NULL,
  CHECK ((estado = 'aberta') = (decidida_por IS NULL)),
  CHECK (estado = 'aberta' OR resposta <> '')
);
CREATE UNIQUE INDEX contestacoes_lancamento ON contestacoes (lancamento_id);
CREATE INDEX contestacoes_pessoa ON contestacoes (pessoa_id, id DESC);
CREATE TRIGGER contestacoes_propria BEFORE INSERT OR UPDATE ON contestacoes
  FOR EACH ROW EXECUTE FUNCTION recusar_decisao_propria('decidida_por');

-- Pontos nunca mudam nem somem: correção é estorno e novo lançamento.
CREATE TABLE lancamentos (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  pessoa_id bigint NOT NULL REFERENCES pessoas,
  valor int NOT NULL,
  fato date NOT NULL,
  competencia date NOT NULL CHECK (extract(day FROM competencia) = 1),
  origem text NOT NULL CHECK (origem IN ('treino','questionario','phishing','reporte','contestacao','ajuste')),
  estorno_de bigint UNIQUE REFERENCES lancamentos,
  conclusao_id bigint REFERENCES conclusoes,
  tentativa_id bigint REFERENCES tentativas,
  resultado_id bigint REFERENCES resultados,
  reporte_id bigint REFERENCES reportes,
  tipo_id bigint REFERENCES tipos_reporte, -- tipo do reporte na hora, para o limite mensal
  contestacao_id bigint REFERENCES contestacoes,
  motivo text NOT NULL DEFAULT '' CHECK (length(motivo) <= 500),
  conta_id bigint REFERENCES contas, -- vazio quando a própria pessoa concluiu online
  criado_em timestamptz NOT NULL,
  CHECK (origem <> 'treino' OR conclusao_id IS NOT NULL),
  CHECK (origem <> 'questionario' OR tentativa_id IS NOT NULL),
  CHECK (origem <> 'phishing' OR resultado_id IS NOT NULL),
  CHECK (origem <> 'reporte' OR (reporte_id IS NOT NULL AND tipo_id IS NOT NULL)),
  CHECK (origem <> 'contestacao' OR contestacao_id IS NOT NULL),
  CHECK (origem <> 'ajuste' OR motivo <> ''),
  CHECK (conta_id IS NOT NULL OR origem IN ('treino','questionario'))
);
-- cada fato pontua uma vez só; o reporte pode voltar a ser validado, e é conferido pela aplicação
CREATE UNIQUE INDEX lancamentos_conclusao ON lancamentos (conclusao_id) WHERE origem = 'treino' AND estorno_de IS NULL;
CREATE UNIQUE INDEX lancamentos_tentativa ON lancamentos (tentativa_id) WHERE origem = 'questionario' AND estorno_de IS NULL;
CREATE UNIQUE INDEX lancamentos_resultado ON lancamentos (resultado_id) WHERE origem = 'phishing' AND estorno_de IS NULL;
CREATE UNIQUE INDEX lancamentos_contestacao ON lancamentos (contestacao_id) WHERE origem = 'contestacao' AND estorno_de IS NULL;
CREATE INDEX lancamentos_pessoa ON lancamentos (pessoa_id, competencia);
CREATE INDEX lancamentos_competencia ON lancamentos (competencia);
CREATE INDEX lancamentos_reporte ON lancamentos (reporte_id) WHERE reporte_id IS NOT NULL;
ALTER TABLE contestacoes ADD FOREIGN KEY (lancamento_id) REFERENCES lancamentos;
CREATE TRIGGER lancamentos_propria BEFORE INSERT ON lancamentos
  FOR EACH ROW EXECUTE FUNCTION recusar_decisao_propria('conta_id');

CREATE FUNCTION recusar_alteracao() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'registro imutável' USING ERRCODE = 'PCT02';
END $$;
CREATE TRIGGER lancamentos_imutaveis BEFORE UPDATE OR DELETE OR TRUNCATE ON lancamentos
  FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();
CREATE TRIGGER semestre_ranking_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON semestre_ranking
  FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();

CREATE FUNCTION encerrado(d date) RETURNS boolean LANGUAGE sql STABLE SET search_path = pct AS
$$ SELECT EXISTS (SELECT 1 FROM semestres WHERE ano = extract(year FROM d) AND sem = CASE WHEN extract(month FROM d) <= 6 THEN 1 ELSE 2 END) $$;

-- O ponto vale no mês do fato. Se o semestre já foi encerrado, vale no mês vigente.
CREATE FUNCTION competencia(fato date, hoje date) RETURNS date LANGUAGE sql STABLE SET search_path = pct AS
$$ SELECT date_trunc('month', CASE WHEN fato > hoje OR encerrado(fato) THEN hoje ELSE fato END)::date $$;

-- Última barreira: nenhum ponto entra em semestre encerrado, mesmo que o encerramento aconteça ao mesmo tempo.
CREATE FUNCTION conferir_semestre() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  PERFORM pg_advisory_xact_lock_shared(727005);
  IF encerrado(NEW.competencia) THEN
    RAISE EXCEPTION 'semestre encerrado' USING ERRCODE = 'PCT03';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER lancamentos_semestre BEFORE INSERT ON lancamentos FOR EACH ROW EXECUTE FUNCTION conferir_semestre();

GRANT SELECT, INSERT, UPDATE ON tipos_reporte, reportes, resultados, contestacoes TO pct_app;
GRANT SELECT, INSERT ON campanhas, lancamentos, semestres, semestre_ranking TO pct_app;
