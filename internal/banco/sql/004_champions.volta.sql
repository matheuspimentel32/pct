ALTER TABLE contestacoes DROP CONSTRAINT contestacoes_lancamento_id_fkey;
DROP TABLE lancamentos, contestacoes, semestre_ranking, semestres, reportes, tipos_reporte;
DELETE FROM importacoes WHERE tipo = 'phishing';
ALTER TABLE importacoes DROP CONSTRAINT importacoes_dono, DROP CONSTRAINT importacoes_tipo_check, DROP campanha_id, ALTER treino_id SET NOT NULL,
  ADD CONSTRAINT importacoes_tipo_check CHECK (tipo IN ('teams','notas'));
DROP TABLE resultados, campanhas;
DROP FUNCTION conferir_semestre(), competencia(date, date), encerrado(date), recusar_alteracao();
ALTER TABLE configuracao DROP pontos_treino, DROP pontos_questionario, DROP pontos_reportou, DROP pontos_ignorou, DROP pontos_clicou, DROP pontos_informou, DROP prazo_contestar, DROP ranking_completo;
