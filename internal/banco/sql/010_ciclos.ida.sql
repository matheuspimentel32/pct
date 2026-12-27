-- Ciclos com nome e datas livres no lugar dos semestres fixos. O encerramento passa a ser automático.
ALTER TABLE configuracao ADD dias_preliminar int NOT NULL DEFAULT 15 CHECK (dias_preliminar BETWEEN 0 AND 90);

CREATE TABLE ciclos (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  nome text NOT NULL CHECK (length(nome) BETWEEN 1 AND 120),
  inicio date NOT NULL,
  fim date NOT NULL, -- último dia que conta
  conta_id bigint REFERENCES contas, -- quem criou; vazio quando veio da migração
  encerrado_em timestamptz, -- preenchido pelo sistema quando o resultado vira definitivo
  CONSTRAINT ciclos_datas CHECK (fim >= inicio AND fim - inicio <= 1100),
  CONSTRAINT ciclos_sem_sobreposicao EXCLUDE USING gist (daterange(inicio, fim, '[]') WITH &&)
);
CREATE UNIQUE INDEX ciclos_nome ON ciclos (lower(nome));
-- Resultado fixado. Mês zero é o ciclo inteiro; os outros são AAAAMM.
CREATE TABLE ciclo_ranking (
  ciclo_id bigint NOT NULL REFERENCES ciclos,
  mes int NOT NULL CHECK (mes = 0 OR mes BETWEEN 195001 AND 220012),
  pessoa_id bigint NOT NULL REFERENCES pessoas,
  posicao int NOT NULL,
  pontos bigint NOT NULL,
  PRIMARY KEY (ciclo_id, mes, pessoa_id)
);

-- Cada semestre encerrado ou com pontos vira um ciclo com o mesmo resultado.
INSERT INTO ciclos (nome, inicio, fim, conta_id, encerrado_em)
SELECT x.sem || 'º semestre de ' || x.ano, make_date(x.ano, x.sem * 6 - 5, 1), (make_date(x.ano, x.sem * 6, 1) + interval '1 month - 1 day')::date, s.conta_id, s.encerrado_em
FROM (SELECT ano, sem FROM semestres
      UNION SELECT extract(year FROM competencia)::int, CASE WHEN extract(month FROM competencia) <= 6 THEN 1 ELSE 2 END FROM lancamentos) x
LEFT JOIN semestres s ON s.ano = x.ano AND s.sem = x.sem ORDER BY x.ano, x.sem;
INSERT INTO ciclo_ranking (ciclo_id, mes, pessoa_id, posicao, pontos)
SELECT c.id, CASE WHEN r.mes = 0 THEN 0 ELSE r.ano * 100 + r.mes END, r.pessoa_id, r.posicao, r.pontos
FROM semestre_ranking r JOIN ciclos c ON c.inicio = make_date(r.ano, r.sem * 6 - 5, 1);
DROP TABLE semestre_ranking, semestres;

CREATE TRIGGER ciclo_ranking_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON ciclo_ranking
  FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();
CREATE TRIGGER ciclos_definitivos BEFORE UPDATE OR DELETE ON ciclos
  FOR EACH ROW WHEN (OLD.encerrado_em IS NOT NULL) EXECUTE FUNCTION recusar_alteracao();

-- A competência passa a ser o dia, porque o ciclo pode começar em qualquer um. Os registros antigos ficam no dia 1 do mês deles.
ALTER TABLE lancamentos DROP CONSTRAINT lancamentos_competencia_check;
CREATE OR REPLACE FUNCTION encerrado(d date) RETURNS boolean LANGUAGE sql STABLE SET search_path = pct AS
$$ SELECT EXISTS (SELECT 1 FROM ciclos WHERE encerrado_em IS NOT NULL AND d BETWEEN inicio AND fim) $$;
-- O ponto vale no dia do fato. Se o ciclo do fato já é definitivo, vale hoje.
CREATE OR REPLACE FUNCTION competencia(fato date, hoje date) RETURNS date LANGUAGE sql STABLE SET search_path = pct AS
$$ SELECT CASE WHEN fato > hoje OR encerrado(fato) THEN hoje ELSE fato END $$;

DROP TRIGGER lancamentos_semestre ON lancamentos;
DROP FUNCTION conferir_semestre();
CREATE FUNCTION conferir_ciclo() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  PERFORM pg_advisory_xact_lock_shared(727005);
  IF encerrado(NEW.competencia) THEN
    RAISE EXCEPTION 'ciclo encerrado' USING ERRCODE = 'PCT03';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER lancamentos_ciclo BEFORE INSERT ON lancamentos FOR EACH ROW EXECUTE FUNCTION conferir_ciclo();

GRANT SELECT, INSERT, UPDATE, DELETE ON ciclos TO pct_app;
GRANT SELECT, INSERT ON ciclo_ranking TO pct_app;
