-- Ações e pontos numa tela só, phishing com todas as situações e reporte que já nasce em análise.
ALTER TABLE configuracao
  ADD pontos_clicou_reportou int NOT NULL DEFAULT 5 CHECK (pontos_clicou_reportou BETWEEN -1000 AND 1000),
  ADD pontos_informou_reportou int NOT NULL DEFAULT 5 CHECK (pontos_informou_reportou BETWEEN -1000 AND 1000);

-- 'reporte': a pessoa reporta e a administração valida. 'administracao': a administração lança para a pessoa.
ALTER TABLE tipos_reporte
  ADD uso text NOT NULL DEFAULT 'reporte' CHECK (uso IN ('reporte','administracao')),
  DROP CONSTRAINT tipos_reporte_pontos_check;
ALTER TABLE tipos_reporte
  ADD CONSTRAINT tipos_reporte_pontos_check CHECK (pontos BETWEEN CASE WHEN uso = 'reporte' THEN 0 ELSE -1000 END AND 1000);

ALTER TABLE lancamentos DROP CONSTRAINT lancamentos_origem_check,
  ADD CONSTRAINT lancamentos_origem_check CHECK (origem IN ('treino','questionario','phishing','reporte','contestacao','ajuste','acao')),
  ADD CONSTRAINT lancamentos_acao CHECK (origem <> 'acao' OR (tipo_id IS NOT NULL AND motivo <> ''));

-- Departamento, localização e gestor são os do arquivo, no dia da campanha.
ALTER TABLE resultados DROP CONSTRAINT resultados_resultado_check,
  ADD CONSTRAINT resultados_resultado_check CHECK (resultado IN ('reportou','ignorou','clicou','clicou_reportou','informou','informou_reportou')),
  ADD departamento text NOT NULL DEFAULT '' CHECK (length(departamento) <= 200),
  ADD localizacao text NOT NULL DEFAULT '' CHECK (length(localizacao) <= 200),
  ADD gestor text NOT NULL DEFAULT '' CHECK (length(gestor) <= 200);

ALTER TABLE reportes DROP CONSTRAINT reportes_check, DROP CONSTRAINT reportes_estado_check, ALTER estado SET DEFAULT 'em_analise';
UPDATE reportes SET estado = 'em_analise' WHERE estado = 'novo';
ALTER TABLE reportes
  ADD CONSTRAINT reportes_estado_check CHECK (estado IN ('em_analise','validado','recusado','duplicado')),
  ADD CONSTRAINT reportes_check CHECK (estado = 'em_analise' OR decidido_por IS NOT NULL);
