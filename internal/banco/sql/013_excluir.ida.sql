-- Excluir campanha e treinamento sem registros. Conclusões, andamentos, resultados, avisos e pontos continuam sem permissão de exclusão.
GRANT DELETE ON treinos, questoes, alternativas, importacoes, campanhas TO pct_app;
