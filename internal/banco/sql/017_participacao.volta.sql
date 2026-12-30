-- Recusa voltar depois da primeira mudança de datas: a versão anterior não sabe guardar a justificativa.
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM ciclo_datas) THEN
    RAISE EXCEPTION 'há ciclo reaberto com datas alteradas: a versão anterior não sabe representá-lo';
  END IF;
END $$;
CREATE OR REPLACE FUNCTION proteger_ciclo() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM ciclo_fechamentos WHERE ciclo_id = OLD.id) THEN
    RAISE EXCEPTION 'ciclo já fechado' USING ERRCODE = 'PCT03';
  END IF;
  RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END $$;
DROP TABLE ciclo_datas;
DROP TRIGGER lancamentos_participacao ON lancamentos;
DROP FUNCTION exigir_participacao();
DROP FUNCTION participa(bigint);
