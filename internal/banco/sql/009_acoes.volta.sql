-- Recusa voltar se já houver ação lançada: o ponto não pode ficar sem origem.
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM lancamentos WHERE origem = 'acao') THEN
    RAISE EXCEPTION 'há ações lançadas pela administração: a versão anterior não sabe representá-las';
  END IF;
END $$;

ALTER TABLE reportes DROP CONSTRAINT reportes_check, DROP CONSTRAINT reportes_estado_check, ALTER estado SET DEFAULT 'novo';
UPDATE reportes SET estado = 'novo' WHERE estado = 'em_analise' AND decidido_por IS NULL;
ALTER TABLE reportes
  ADD CONSTRAINT reportes_estado_check CHECK (estado IN ('novo','em_analise','validado','recusado','duplicado')),
  ADD CONSTRAINT reportes_check CHECK ((estado = 'novo') = (decidido_por IS NULL));

-- Perde-se a informação de que a pessoa também reportou, e o departamento, a localização e o gestor do arquivo.
ALTER TABLE resultados DROP CONSTRAINT resultados_resultado_check;
UPDATE resultados SET resultado = replace(resultado, '_reportou', '') WHERE resultado LIKE '%\_reportou';
ALTER TABLE resultados
  ADD CONSTRAINT resultados_resultado_check CHECK (resultado IN ('reportou','ignorou','clicou','informou')),
  DROP departamento, DROP localizacao, DROP gestor;

ALTER TABLE lancamentos DROP CONSTRAINT lancamentos_acao, DROP CONSTRAINT lancamentos_origem_check,
  ADD CONSTRAINT lancamentos_origem_check CHECK (origem IN ('treino','questionario','phishing','reporte','contestacao','ajuste'));

DELETE FROM tipos_reporte WHERE uso = 'administracao';
ALTER TABLE tipos_reporte DROP CONSTRAINT tipos_reporte_pontos_check, DROP uso;
ALTER TABLE tipos_reporte ADD CONSTRAINT tipos_reporte_pontos_check CHECK (pontos BETWEEN 0 AND 1000);

ALTER TABLE configuracao DROP pontos_clicou_reportou, DROP pontos_informou_reportou;
