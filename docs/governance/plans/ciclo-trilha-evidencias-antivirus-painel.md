# Plano: ranking, fechamento do ciclo, trilha protegida, evidências, antivírus e painel

Origem: pedido do dono em 2026-12-30, com seis itens. **Situação: Gates 1, 2 e 3 aprovados em 2026-12-30, com a opção A em D1 a D4. Gate 4 aprovado em 2026-12-30, sem teste do dono.** Zonas proibidas: permissões, migrações e auditoria.

Fora do escopo, por decisão do dono: visão do gestor, trilhas automáticas, dupla aprovação e o que não estiver citado.

## O que já existe e será reaproveitado

| Item | Já existe | Falta |
| --- | --- | --- |
| 1. Ranking | O servidor já corta na 10ª posição, com empate, e a permissão `ranking.completo` já é só do Visualizador e do Administrador (e da root) | Tirar a opção que libera para todos; mostrar a própria posição separada |
| 2. Ciclo | Datas livres, período preliminar, cópia do ranking e trava de simultaneidade | Fechamento manual, versões, reabertura, CSV. O fechamento automático sai |
| 3. Trilha | A aplicação já só insere e lê, e não é dona da tabela | Gatilhos, encadeamento, verificação e alerta |
| 4. Evidências | CSV protegido contra fórmula; texto da declaração e versão do material já ficam gravados | O pacote |
| 5. Antivírus | Todo envio passa por uma função só (`receber`); hash calculado | Verificação, situação do serviço e revisão do acervo |
| 6. Painel | Cálculo de situação por pessoa e treinamento; totais por campanha | A tela e a lista de pessoas e treinamentos com filtros |

Nenhuma permissão nova: cada rota usa uma permissão que hoje só o Administrador e a root têm. `champions.gerir` no ciclo, `auditoria.ver` na trilha, `pessoas.gerir` nas evidências e no painel, `sistema.gerir` no antivírus.

## Desenho

**1. Ranking.** Sem migração: a coluna da opção antiga fica no banco, sem uso. A tela continua mostrando quantos participam.

**2. Ciclo.** Futuro, Em andamento, Resultado preliminar, Aguardando fechamento e Fechado são calculados pelas datas e pelo último fechamento. A tela de fechamento mostra o resumo e as pendências, com link para cada uma; sem pendência, pede observação e "confirmar". A checagem e a cópia ficam na mesma transação, com a trava que já existe. A cópia guarda nome e departamento do dia, o ciclo inteiro e cada mês, os valores de todas as ações e as regras.
Hoje, ponto decidido depois do fechamento entra no ciclo atual. **Isso muda:** ele fica na data do fato, só no histórico, com aviso, e não conta em outro ciclo.

**3. Trilha.** O elo (posição e hash) fica em outra tabela, que só o banco grava. O cálculo acontece no fim de cada transação, um por vez, para não travar as ações. A verificação refaz os hashes no programa, em partes, e acha registro alterado, excluído, sem elo e trilha cortada no fim. O hash vai também no envio ao SIEM, para comparação. O superusuário e o dono das tabelas ainda conseguem desligar os gatilhos: a cópia no SIEM é a proteção complementar, e isso entra na documentação.

**4. Evidências.** ZIP montado em memória e enviado direto, sem passar pelo disco. Resumo em HTML para impressão, um CSV por assunto e `SHA256SUMS.txt`. Pendências são as de hoje; o resto segue o período. A auditoria guarda também o hash do ZIP.

**5. Antivírus.** Conversa direta com o `clamd` pelo comando `INSTREAM`, sem biblioteca nova. O arquivo fica em `quarentena/`; só depois de aprovado é lido, movido e registrado. Sem endereço configurado, todo envio é recusado. Configuração do `clamd` no repositório, com 520 MB nos limites e `AlertExceedsMax yes`: sem isso, o ClamAV responde "limpo" ao que passa do limite. PDF com senha é recusado, porque não dá para verificar. A situação e a data das assinaturas aparecem em Configurações, com teste pelo EICAR e revisão do acervo.

**6. Painel.** Acima das pendências do Administrador; a root, que hoje vai direto para Configurações, também passa a vê-lo.

| Indicador | Cálculo |
| --- | --- |
| Conclusão dos obrigatórios | Pares pessoa e treinamento em dia ÷ pares no público-alvo, hoje. Com período: concluídos nele, pela regra do relatório por ano |
| Atrasados | Pares com prazo vencido hoje. O período não se aplica, e a tela diz isso |
| Phishing | Clicou, informou e reportou ÷ quem recebeu, por campanha no período. Quem informou também clicou |
| Reportes e contestações | Sem decisão, pela data da ocorrência |
| Departamento | O atual da pessoa |

Sem dados, aparece "Sem dados no período", e não 0%. Cada número abre a lista com os mesmos filtros.

## Gate 2: ClamAV

Serviço à parte, dos repositórios do Ubuntu: `clamav-daemon` e `clamav-freshclam` 1.5.5, licença GPL-2.0. Nada entra no `go.mod`. O `freshclam` mantém as assinaturas. O protocolo não tem senha nem criptografia: só socket local ou rede interna. Consome bastante memória; medir neste computador, que tem 9 GB. Nos testes automáticos, um `clamd` real com uma base mínima que só reconhece o EICAR, mais uma rodada com as assinaturas oficiais. O EICAR fica dividido no código, para o antivírus do Windows não apagar o arquivo do teste.

## Decisões do dono

| Nº | Pergunta | Recomendada (A) | Alternativa (B) |
| --- | --- | --- | --- |
| D1 | Quando fechar? | Só em "Aguardando fechamento" | Também no preliminar, sem pendências |
| D2 | Ao reabrir, os pontos que chegaram depois do fechamento contam na nova versão? | Sim: corrigir isso é o motivo comum de reabrir | Não, continuam só no histórico |
| D3 | Arquivos já guardados, antes da primeira verificação | Bloqueados até serem verificados | Disponíveis até a verificação |
| D4 | Gate 4 | Um no fim, com um commit por item. Push só depois dele | Um por item, com pausa |

## Suposições

1. Ciclo que já foi fechado não muda nome nem datas e não é excluído, mesmo reaberto. Reaberto, volta a "Aguardando fechamento".
2. Os ciclos já definitivos viram a versão 1, "fechado pelo sistema", com o nome e o departamento de hoje e sem cópia das regras, que não foram guardadas.
3. Quem saiu da empresa continua fora do ranking na tela. A cópia e o CSV, só do Administrador, mostram todos.
4. Pendência do ciclo: reporte com ocorrência nele, ou contestação de ponto ou fato dele.
5. A root fecha e reabre, porque tem todas as permissões.
6. Arquivo guardado com ameaça: apagado do disco, com nome e hash mantidos, e alerta ao Administrador.
7. Alerta quando as assinaturas têm mais de 3 dias.

## Migrações

Ensaiadas em 2026-12-30 numa cópia com dados fictícios e um ciclo já fechado.

| Nº | Muda | O que a volta perde |
| --- | --- | --- |
| 014 | Fechamentos, reaberturas e resultados; sai `ciclo_ranking` | **Recusada** depois do primeiro fechamento ou reabertura pela administração |
| 015 | Gatilhos, elos e verificações da auditoria | Elos e verificações. Os registros ficam |
| 016 | Situação dos arquivos e do antivírus | Só essa situação |

**Rollback:** backup, parar o sistema, `pct migrar 13` com a versão nova e só então o programa antigo.

**Visto pela IA no ensaio:**
- Ida, volta e ida de novo: schema e dados idênticos depois da volta.
- Com o usuário da aplicação, alterar, excluir e truncar a auditoria: "permission denied". Com o dono das tabelas: barrado pelo gatilho.
- 2.400 transações em 24 conexões, com travas cruzadas: nenhuma falha, cadeia íntegra. Registro alterado por superusuário: apontado.
- Ciclo fechado: mudar, excluir, fechar de novo sem reabrir e completar cópia antiga, tudo recusado. Reabrir e gravar a versão 2: funciona, e a versão 1 fica.

**Não testado:** nada do ClamAV, que depende do Gate 2.

## Testes de cada item

Sucesso, erro e permissão, com cada perfil. Travas desligadas uma a uma. No fim: `scripts/verificar.sh`, ataque web nos dois modos, telas em 7 tamanhos e 2 idiomas, `spec.md`, `aws.md`, `testes.md`, `risk-impact.md` e `checklist-g5.md`.

## SQL

**014, Fechamento, ida**

```sql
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
```

**014, Fechamento, volta**

```sql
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
```

**015, Trilha, ida**

```sql
-- Trilha protegida: registro que não muda, encadeado por hash, com verificação guardada.
REVOKE UPDATE, DELETE, TRUNCATE ON auditoria FROM pct_app;
CREATE TRIGGER auditoria_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON auditoria FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();

-- O elo fica em outra tabela, gravada só pelo banco: a aplicação lê, mas não escreve.
CREATE TABLE auditoria_elos (
  posicao bigint PRIMARY KEY CHECK (posicao > 0),
  auditoria_id bigint NOT NULL UNIQUE REFERENCES auditoria,
  hash bytea NOT NULL CHECK (length(hash) = 32)
);
-- Cada campo leva o próprio tamanho na frente, para dois registros diferentes nunca darem o mesmo texto.
CREATE FUNCTION auditoria_hash(anterior bytea, pos bigint, a auditoria) RETURNS bytea LANGUAGE sql IMMUTABLE SET search_path = pct AS $$
  SELECT sha256(anterior || convert_to((SELECT string_agg(octet_length(v) || ':' || v, '' ORDER BY n) FROM unnest(ARRAY[pos::text, a.id::text,
    (extract(epoch FROM a.quando) * 1000000)::bigint::text, coalesce(a.conta_id::text, ''), a.acao, a.alvo, a.resultado, a.detalhe, a.ip, a.navegador, a.rota, a.pedido])
    WITH ORDINALITY x(v, n)), 'UTF8')) $$;
CREATE FUNCTION encadear_auditoria() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pct, pg_temp AS $$
DECLARE u auditoria_elos;
BEGIN
  PERFORM pg_advisory_xact_lock(727008); -- uma gravação por vez, só no instante de confirmar a transação
  SELECT * INTO u FROM auditoria_elos ORDER BY posicao DESC LIMIT 1;
  INSERT INTO auditoria_elos VALUES (coalesce(u.posicao, 0) + 1, NEW.id, auditoria_hash(coalesce(u.hash, ''), coalesce(u.posicao, 0) + 1, NEW));
  RETURN NULL;
END $$;
REVOKE EXECUTE ON FUNCTION encadear_auditoria() FROM PUBLIC;
DO $$ -- os registros atuais entram na ordem em que foram numerados
DECLARE a auditoria; h bytea := ''; n bigint := 0;
BEGIN
  FOR a IN SELECT * FROM auditoria ORDER BY id LOOP
    n := n + 1; h := auditoria_hash(h, n, a);
    INSERT INTO auditoria_elos VALUES (n, a.id, h);
  END LOOP;
END $$;
-- Adiado para o fim da transação: a trava não cruza com as travas das ações, e a ordem é a de confirmação.
CREATE CONSTRAINT TRIGGER auditoria_encadear AFTER INSERT ON auditoria DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION encadear_auditoria();
CREATE TRIGGER auditoria_elos_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON auditoria_elos FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();

CREATE TABLE auditoria_verificacoes (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  quando timestamptz NOT NULL,
  conta_id bigint REFERENCES contas, -- vazio: verificação diária
  conferidos bigint NOT NULL,
  posicao bigint NOT NULL, -- último elo conferido e o hash dele: denuncia quem cortar o fim da trilha
  hash bytea NOT NULL,
  divergente bigint, -- primeiro registro que não confere; vazio quando está íntegra
  motivo text NOT NULL DEFAULT '' CHECK (motivo IN ('','alterado','excluido','sem_elo','fim_cortado')),
  CHECK ((divergente IS NULL) = (motivo = ''))
);
CREATE TRIGGER auditoria_verificacoes_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON auditoria_verificacoes FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();
INSERT INTO tarefas VALUES ('verificar_auditoria', '2000-01-01');
GRANT SELECT ON auditoria_elos TO pct_app;
GRANT SELECT, INSERT ON auditoria_verificacoes TO pct_app;
```

**015, Trilha, volta**

```sql
-- Os registros da auditoria ficam. Perdem-se os elos e o histórico de verificações.
DELETE FROM tarefas WHERE nome = 'verificar_auditoria';
DROP TABLE auditoria_verificacoes;
DROP TRIGGER auditoria_encadear ON auditoria;
DROP FUNCTION encadear_auditoria();
DROP FUNCTION auditoria_hash(bytea, bigint, auditoria);
DROP TABLE auditoria_elos;
DROP TRIGGER auditoria_imutavel ON auditoria;
```

**016, Antivírus, ida**

```sql
-- Antivírus: situação de cada arquivo guardado e do serviço.
ALTER TABLE arquivos
  ADD verificado_em timestamptz, -- vazio: guardado antes do antivírus e ainda não verificado
  ADD ameaca text NOT NULL DEFAULT '' CHECK (length(ameaca) <= 200);
ALTER TABLE marca ADD verificada_em timestamptz;
CREATE TABLE antivirus (
  unica boolean PRIMARY KEY DEFAULT true CHECK (unica),
  conferido_em timestamptz,
  versao text NOT NULL DEFAULT '',
  assinaturas_em timestamptz,
  falhou_em timestamptz, -- vazio quando a última conferência deu certo
  falha text NOT NULL DEFAULT ''
);
INSERT INTO antivirus DEFAULT VALUES;
INSERT INTO tarefas VALUES ('antivirus', '2000-01-01');
GRANT SELECT, UPDATE ON antivirus TO pct_app;
```

**016, Antivírus, volta**

```sql
DELETE FROM tarefas WHERE nome = 'antivirus';
DROP TABLE antivirus;
ALTER TABLE marca DROP verificada_em;
ALTER TABLE arquivos DROP verificado_em, DROP ameaca;
```
