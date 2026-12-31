-- Recusa voltar se alguma conclusão tem validade diferente da do cadastro: a versão anterior não sabe guardá-la.
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM conclusoes c JOIN treinos t ON t.id = c.treino_id WHERE c.validade <> t.validade) THEN
    RAISE EXCEPTION 'há conclusão com validade diferente da do cadastro: a versão anterior não sabe representá-la';
  END IF;
END $$;
DROP TRIGGER conclusoes_validade ON conclusoes;
DROP FUNCTION guardar_validade();
ALTER TABLE conclusoes DROP COLUMN validade;
