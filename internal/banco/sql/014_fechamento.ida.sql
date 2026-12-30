-- Fechamento formal do ciclo: cada fechamento é uma versão com cópia imutável do resultado e das regras.
CREATE TABLE ciclo_fechamentos (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  ciclo_id bigint NOT NULL REFERENCES ciclos,
  versao int NOT NULL CHECK (versao > 0),
  nome text NOT NULL,
  inicio date NOT NULL,
  fim date NOT NULL,
  fechado_em timestamptz NOT NULL,
  fechado_por bigint REFERENCES contas, -- vazio: fechado sozinho pela versão anterior do sistema
  observacao text NOT NULL CHECK (length(observacao) <= 2000),
  regras jsonb, -- valores das ações e regras do ciclo naquele dia; vazio nos fechamentos antigos
  UNIQUE (ciclo_id, versao),
  CHECK (fechado_por IS NULL OR (observacao <> '' AND regras IS NOT NULL))
);
CREATE TABLE ciclo_reaberturas (
  fechamento_id bigint PRIMARY KEY REFERENCES ciclo_fechamentos,
  reaberto_em timestamptz NOT NULL,
  reaberto_por bigint NOT NULL REFERENCES contas,
  justificativa text NOT NULL CHECK (length(justificativa) BETWEEN 1 AND 2000)
);
-- Mês zero é o ciclo inteiro; os outros são AAAAMM. Nome e departamento são os do dia do fechamento.
CREATE TABLE ciclo_resultados (
  fechamento_id bigint NOT NULL REFERENCES ciclo_fechamentos,
  mes int NOT NULL CHECK (mes = 0 OR mes BETWEEN 195001 AND 220012),
  pessoa_id bigint NOT NULL REFERENCES pessoas,
  nome text NOT NULL,
  departamento text NOT NULL,
  posicao int NOT NULL,
  pontos bigint NOT NULL,
  PRIMARY KEY (fechamento_id, mes, pessoa_id)
);
CREATE FUNCTION ciclo_fechado(c bigint) RETURNS boolean LANGUAGE sql STABLE SET search_path = pct AS
$$ SELECT EXISTS (SELECT 1 FROM ciclo_fechamentos f WHERE f.ciclo_id = c AND NOT EXISTS (SELECT 1 FROM ciclo_reaberturas r WHERE r.fechamento_id = f.id)) $$;

-- O que já era definitivo vira a versão 1.
INSERT INTO ciclo_fechamentos (ciclo_id, versao, nome, inicio, fim, fechado_em, observacao)
SELECT id, 1, nome, inicio, fim, encerrado_em, '' FROM ciclos WHERE encerrado_em IS NOT NULL ORDER BY inicio;
INSERT INTO ciclo_resultados
SELECT f.id, r.mes, r.pessoa_id, p.nome, coalesce(a.nome, ''), r.posicao, r.pontos
FROM ciclo_ranking r JOIN ciclo_fechamentos f ON f.ciclo_id = r.ciclo_id JOIN pessoas p ON p.id = r.pessoa_id LEFT JOIN areas a ON a.id = p.area_id;
DROP TABLE ciclo_ranking;
DROP TRIGGER ciclos_definitivos ON ciclos;

-- O ponto fica sempre no dia do fato. O resultado fechado é a cópia, então o que chega depois não o altera.
CREATE OR REPLACE FUNCTION competencia(fato date, hoje date) RETURNS date LANGUAGE sql STABLE SET search_path = pct AS
$$ SELECT least(fato, hoje) $$;
DROP TRIGGER lancamentos_ciclo ON lancamentos;
DROP FUNCTION conferir_ciclo();
DROP FUNCTION encerrado(date);
ALTER TABLE ciclos DROP encerrado_em;

CREATE TRIGGER ciclo_fechamentos_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON ciclo_fechamentos FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();
CREATE TRIGGER ciclo_reaberturas_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON ciclo_reaberturas FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();
CREATE TRIGGER ciclo_resultados_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON ciclo_resultados FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();

-- Ciclo que já foi fechado uma vez não muda nem é excluído, mesmo reaberto.
CREATE FUNCTION proteger_ciclo() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM ciclo_fechamentos WHERE ciclo_id = OLD.id) THEN
    RAISE EXCEPTION 'ciclo já fechado' USING ERRCODE = 'PCT03';
  END IF;
  RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END $$;
CREATE TRIGGER ciclos_protegidos BEFORE UPDATE OR DELETE ON ciclos FOR EACH ROW EXECUTE FUNCTION proteger_ciclo();
-- Só fecha o que está aberto, e a versão é sempre a seguinte.
CREATE FUNCTION conferir_fechamento() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  PERFORM pg_advisory_xact_lock(727005);
  IF ciclo_fechado(NEW.ciclo_id) OR NEW.versao <> (SELECT coalesce(max(versao), 0) + 1 FROM ciclo_fechamentos WHERE ciclo_id = NEW.ciclo_id) THEN
    RAISE EXCEPTION 'ciclo já fechado' USING ERRCODE = 'PCT03';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER ciclo_fechamentos_conferir BEFORE INSERT ON ciclo_fechamentos FOR EACH ROW EXECUTE FUNCTION conferir_fechamento();
-- O resultado só entra na mesma transação do fechamento: ninguém completa uma cópia antiga.
CREATE FUNCTION conferir_resultado() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM ciclo_fechamentos WHERE id = NEW.fechamento_id AND xmin = pg_current_xact_id()::xid) THEN
    RAISE EXCEPTION 'fechamento já gravado' USING ERRCODE = 'PCT02';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER ciclo_resultados_conferir BEFORE INSERT ON ciclo_resultados FOR EACH ROW EXECUTE FUNCTION conferir_resultado();

GRANT SELECT, INSERT ON ciclo_fechamentos, ciclo_reaberturas, ciclo_resultados TO pct_app;
