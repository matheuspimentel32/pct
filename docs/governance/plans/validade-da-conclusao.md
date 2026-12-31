# Plano: validade guardada em cada conclusão

Origem: resposta do dono em 2026-12-30 à suposição 9 ("Ok, siga a recomendação"). **Situação: Gates 1, 3 e 4 aprovados em 2026-12-30. Fechado.** Zona proibida: migração. Nenhuma permissão nova e nenhuma biblioteca nova.

## Problema

A validade é lida do cadastro do treinamento a cada consulta. Se ela cai de 24 para 12 meses, quem estava em dia pode vencer na hora, e o "válido até" de um pacote de evidências muda depois do fato.

## Desenho

Cada conclusão guarda a validade em vigor quando foi registrada. Mudar o cadastro vale só para as próximas.

| Onde | Hoje | Depois |
| --- | --- | --- |
| Situação da pessoa, avisos e painel (`situacao.go`) | validade do cadastro | validade da última conclusão; sem conclusão, a do cadastro |
| Relatório por ano (`relatorios.go`) | validade do cadastro | validade da conclusão |
| Pacote de evidências (`evidencias.go`) | validade do cadastro | validade da conclusão |
| Pontos uma vez por validade (`pontos.go`) | validade do cadastro | validade da conclusão mais antiga das duas comparadas |
| Tela de cadastro | sem aviso | nota nos dois idiomas: a mudança vale só para as próximas conclusões |

Quem grava o valor é o banco, e não o programa: nenhuma origem esquece de gravar, e o valor não pode ser alterado depois.

## Suposições

1. **Conclusões já registradas** ficam com a validade que está no cadastro no dia da migração. A validade antiga não foi guardada junto delas, então mudanças feitas antes não são desfeitas.
2. **Presença lançada com data passada** usa a validade do dia do lançamento, e não a da data da turma.
3. **Aumentar a validade** também não estende conclusões antigas. A regra é a mesma nos dois sentidos.

## Migração 018, ida

```sql
-- Cada conclusão guarda a validade em vigor quando foi registrada. Mudar o cadastro vale só para as próximas.
ALTER TABLE conclusoes ADD COLUMN validade int CHECK (validade BETWEEN 1 AND 3650);
UPDATE conclusoes c SET validade = t.validade FROM treinos t WHERE t.id = c.treino_id;
ALTER TABLE conclusoes ALTER COLUMN validade SET NOT NULL;
CREATE FUNCTION guardar_validade() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    SELECT validade INTO NEW.validade FROM treinos WHERE id = NEW.treino_id;
  ELSIF NEW.validade IS DISTINCT FROM OLD.validade THEN
    RAISE EXCEPTION 'registro imutável' USING ERRCODE = 'PCT02';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER conclusoes_validade BEFORE INSERT OR UPDATE ON conclusoes FOR EACH ROW EXECUTE FUNCTION guardar_validade();
```

## Migração 018, volta

```sql
-- Recusa voltar se alguma conclusão tem validade diferente da do cadastro: a versão anterior não sabe guardá-la.
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM conclusoes c JOIN treinos t ON t.id = c.treino_id WHERE c.validade <> t.validade) THEN
    RAISE EXCEPTION 'há conclusão com validade diferente da do cadastro: a versão anterior não sabe representá-la';
  END IF;
END $$;
DROP TRIGGER conclusoes_validade ON conclusoes;
DROP FUNCTION guardar_validade();
ALTER TABLE conclusoes DROP COLUMN validade;
```

Ensaio em 2026-12-30, num banco temporário na versão 017, com dados sintéticos: ida, volta e ida sem erro e com o schema idêntico; com o cadastro de 730 para 365 dias, a conclusão antiga ficou com 730 e as novas, com 365, mesmo tentando gravar 3000; alterar a validade guardada foi recusado; a volta foi recusada depois que as validades ficaram diferentes.

## Testes previstos

- Reduzir e aumentar a validade: situação, painel, relatório, evidências e avisos de quem já concluiu não mudam; uma conclusão nova usa o valor novo.
- Pontos: a renovação segue a validade da conclusão anterior.
- Todas as origens (online, manual, Teams e notas) gravam a validade.
- Cada trava desligada precisa ser pega por um teste. Verificação completa com `scripts/verificar.sh`.

## Visto pela IA (2026-12-30)

- Quatro testes novos em `internal/web/validade_test.go`. Dez travas desligadas, uma a uma, todas pegas.
- `scripts/verificar.sh` completo, com a máquina livre: 138 testes, sem falha e sem teste pulado; lint, vulnerabilidades e segredos sem achado.
- `scripts/ataque-web.py --banco-fora` em duas cópias novas: 1.199 ataques com SSO e 1.479 sem SSO, nenhum passou. As cópias usaram a base mínima do ClamAV, que só reconhece o EICAR, e foram apagadas.
- Tela de cadastro (edição e novo) em 7 tamanhos e 2 idiomas: 28 medições, nenhum problema. O aviso aparece na edição e não no cadastro novo.
- Demonstração: backup em `.dados/backup-antes-018`, restaurado e idêntico; atualizada com a 018. Só mudaram a auditoria e o registro de versões.

### Causa da falha da rodada anterior

Confirmada, e **não é desta funcionalidade**. Os dois erros 500 saíram na mesma tela, `/gestao/ciclos`. O PostgreSQL superestima o custo da consulta dela e aciona a compilação (JIT): 281 dos 297 ms, contra 0,16 ms sem JIT. Com a CPU ocupada por outro projeto, a compilação passa do limite de 15 segundos por consulta, o banco cancela e a tela dá 500.

Prova, numa cópia com o banco preso a um núcleo disputado por 90 processos: com JIT, 500 por `statement timeout` (57014); sem JIT, 200 em 0,3 s; `/gestao/treinos`, 200 nos dois casos. Os três estouros de 10 minutos ocorreram na mesma rodada, com a máquina ocupada; com ela livre, a verificação inteira termina em menos de dois minutos.

A consulta não foi alterada, por estar fora desta funcionalidade. O ajuste ficou em `checklist-g5.md`, Infraestrutura.

## Não verificado

- A mudança de validade feita por uma pessoa no navegador, e celular e TV reais.

## Riscos

- **Volta limitada:** depois da primeira mudança de validade com conclusões registradas, não dá para voltar à versão 017 sem perder informação, e a migração recusa.
- **Regra mais dura não alcança quem já concluiu:** se a empresa precisar que todos refaçam antes, reduzir a validade não basta.
