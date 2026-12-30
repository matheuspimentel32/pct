-- Recusa voltar depois do primeiro fechamento formal ou reabertura: a versão anterior não sabe guardá-los.
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM ciclo_fechamentos WHERE fechado_por IS NOT NULL) OR EXISTS (SELECT 1 FROM ciclo_reaberturas) THEN
    RAISE EXCEPTION 'há ciclo fechado ou reaberto pela administração: a versão anterior não sabe representá-lo';
  END IF;
END $$;
DROP TRIGGER ciclos_protegidos ON ciclos;
DROP FUNCTION proteger_ciclo();
ALTER TABLE ciclos ADD encerrado_em timestamptz;
UPDATE ciclos c SET encerrado_em = f.fechado_em FROM ciclo_fechamentos f WHERE f.ciclo_id = c.id;
CREATE TABLE ciclo_ranking (
  ciclo_id bigint NOT NULL REFERENCES ciclos,
  mes int NOT NULL CHECK (mes = 0 OR mes BETWEEN 195001 AND 220012),
  pessoa_id bigint NOT NULL REFERENCES pessoas,
  posicao int NOT NULL,
  pontos bigint NOT NULL,
  PRIMARY KEY (ciclo_id, mes, pessoa_id)
);
INSERT INTO ciclo_ranking SELECT f.ciclo_id, r.mes, r.pessoa_id, r.posicao, r.pontos FROM ciclo_resultados r JOIN ciclo_fechamentos f ON f.id = r.fechamento_id;
DROP FUNCTION ciclo_fechado(bigint);
DROP TABLE ciclo_resultados, ciclo_reaberturas, ciclo_fechamentos;
DROP FUNCTION conferir_resultado();
DROP FUNCTION conferir_fechamento();
CREATE TRIGGER ciclo_ranking_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON ciclo_ranking
  FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();
CREATE TRIGGER ciclos_definitivos BEFORE UPDATE OR DELETE ON ciclos
  FOR EACH ROW WHEN (OLD.encerrado_em IS NOT NULL) EXECUTE FUNCTION recusar_alteracao();
CREATE FUNCTION encerrado(d date) RETURNS boolean LANGUAGE sql STABLE SET search_path = pct AS
$$ SELECT EXISTS (SELECT 1 FROM ciclos WHERE encerrado_em IS NOT NULL AND d BETWEEN inicio AND fim) $$;
CREATE OR REPLACE FUNCTION competencia(fato date, hoje date) RETURNS date LANGUAGE sql STABLE SET search_path = pct AS
$$ SELECT CASE WHEN fato > hoje OR encerrado(fato) THEN hoje ELSE fato END $$;
CREATE FUNCTION conferir_ciclo() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  PERFORM pg_advisory_xact_lock_shared(727005);
  IF encerrado(NEW.competencia) THEN
    RAISE EXCEPTION 'ciclo encerrado' USING ERRCODE = 'PCT03';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER lancamentos_ciclo BEFORE INSERT ON lancamentos FOR EACH ROW EXECUTE FUNCTION conferir_ciclo();
GRANT SELECT, INSERT ON ciclo_ranking TO pct_app;
