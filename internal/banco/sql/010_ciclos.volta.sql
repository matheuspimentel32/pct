-- Recusa voltar se houver resultado definitivo de um ciclo que não seja um semestre: ele se perderia.
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM ciclos WHERE encerrado_em IS NOT NULL AND NOT (extract(month FROM inicio) IN (1, 7) AND extract(day FROM inicio) = 1
             AND fim = (inicio + interval '6 months - 1 day')::date)) THEN
    RAISE EXCEPTION 'há ciclo definitivo que não é um semestre: a versão anterior não sabe representá-lo';
  END IF;
END $$;

CREATE TABLE semestres (
  ano int NOT NULL CHECK (ano BETWEEN 1950 AND 2200),
  sem int NOT NULL CHECK (sem IN (1,2)),
  encerrado_em timestamptz NOT NULL,
  conta_id bigint NOT NULL REFERENCES contas,
  PRIMARY KEY (ano, sem)
);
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
-- A versão anterior exige uma conta no encerramento. O automático fica no nome de quem criou o ciclo ou da conta mais antiga.
INSERT INTO semestres (ano, sem, encerrado_em, conta_id)
SELECT extract(year FROM inicio), CASE WHEN extract(month FROM inicio) = 1 THEN 1 ELSE 2 END, encerrado_em, coalesce(conta_id, (SELECT min(id) FROM contas)) FROM ciclos WHERE encerrado_em IS NOT NULL;
INSERT INTO semestre_ranking (ano, sem, mes, pessoa_id, posicao, pontos)
SELECT extract(year FROM c.inicio), CASE WHEN extract(month FROM c.inicio) = 1 THEN 1 ELSE 2 END, r.mes % 100, r.pessoa_id, r.posicao, r.pontos FROM ciclo_ranking r JOIN ciclos c ON c.id = r.ciclo_id;
DROP TABLE ciclo_ranking, ciclos;
CREATE TRIGGER semestre_ranking_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON semestre_ranking
  FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();

-- A competência volta a ser o primeiro dia do mês.
ALTER TABLE lancamentos DISABLE TRIGGER lancamentos_imutaveis;
UPDATE lancamentos SET competencia = date_trunc('month', competencia)::date WHERE extract(day FROM competencia) <> 1;
ALTER TABLE lancamentos ENABLE TRIGGER lancamentos_imutaveis;
ALTER TABLE lancamentos ADD CONSTRAINT lancamentos_competencia_check CHECK (extract(day FROM competencia) = 1);

CREATE OR REPLACE FUNCTION encerrado(d date) RETURNS boolean LANGUAGE sql STABLE SET search_path = pct AS
$$ SELECT EXISTS (SELECT 1 FROM semestres WHERE ano = extract(year FROM d) AND sem = CASE WHEN extract(month FROM d) <= 6 THEN 1 ELSE 2 END) $$;
CREATE OR REPLACE FUNCTION competencia(fato date, hoje date) RETURNS date LANGUAGE sql STABLE SET search_path = pct AS
$$ SELECT date_trunc('month', CASE WHEN fato > hoje OR encerrado(fato) THEN hoje ELSE fato END)::date $$;

DROP TRIGGER lancamentos_ciclo ON lancamentos;
DROP FUNCTION conferir_ciclo();
CREATE FUNCTION conferir_semestre() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  PERFORM pg_advisory_xact_lock_shared(727005);
  IF encerrado(NEW.competencia) THEN
    RAISE EXCEPTION 'semestre encerrado' USING ERRCODE = 'PCT03';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER lancamentos_semestre BEFORE INSERT ON lancamentos FOR EACH ROW EXECUTE FUNCTION conferir_semestre();
GRANT SELECT, INSERT ON semestres, semestre_ranking TO pct_app;

ALTER TABLE configuracao DROP dias_preliminar;
