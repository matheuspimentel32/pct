-- Quem não participa do Security Champions não recebe ponto novo, de nenhuma origem. Estorno é correção e continua valendo.
CREATE FUNCTION participa(bigint) RETURNS boolean LANGUAGE sql STABLE SET search_path = pct AS
$$ SELECT p.situacao = 'ativo' AND CASE p.ranking WHEN 'fora' THEN false WHEN 'dentro' THEN true ELSE NOT coalesce(a.fora_ranking, false) END
   FROM pessoas p LEFT JOIN areas a ON a.id = p.area_id WHERE p.id = $1 $$;
CREATE FUNCTION exigir_participacao() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  IF NEW.estorno_de IS NULL AND participa(NEW.pessoa_id) IS NOT TRUE THEN
    RAISE EXCEPTION 'pessoa fora do Security Champions' USING ERRCODE = 'PCT04';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER lancamentos_participacao BEFORE INSERT ON lancamentos FOR EACH ROW EXECUTE FUNCTION exigir_participacao();

-- Datas de um ciclo reaberto: cada mudança fica registrada, com o antes, o depois e a justificativa.
CREATE TABLE ciclo_datas (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  ciclo_id bigint NOT NULL REFERENCES ciclos,
  inicio_antes date NOT NULL,
  fim_antes date NOT NULL,
  inicio date NOT NULL,
  fim date NOT NULL CHECK (fim >= inicio),
  alterado_em timestamptz NOT NULL,
  alterado_por bigint NOT NULL REFERENCES contas,
  justificativa text NOT NULL CHECK (length(justificativa) BETWEEN 1 AND 2000)
);
CREATE TRIGGER ciclo_datas_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON ciclo_datas FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();
GRANT SELECT, INSERT ON ciclo_datas TO pct_app;

-- Ciclo que já foi fechado: enquanto estiver reaberto, só as datas mudam. Excluir continua proibido.
CREATE OR REPLACE FUNCTION proteger_ciclo() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM ciclo_fechamentos WHERE ciclo_id = OLD.id) THEN
    IF TG_OP = 'UPDATE' AND NOT ciclo_fechado(OLD.id) AND to_jsonb(NEW) - 'inicio' - 'fim' = to_jsonb(OLD) - 'inicio' - 'fim' THEN
      RETURN NEW;
    END IF;
    RAISE EXCEPTION 'ciclo já fechado' USING ERRCODE = 'PCT03';
  END IF;
  RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END $$;
