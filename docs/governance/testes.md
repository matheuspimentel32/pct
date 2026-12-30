# Testes e ensaios

Roteiro do que rodar antes do Gate 4 e antes do Gate 5. Complementa a seção 7.3 do baseline. Use a parte que se aplica à mudança e diga, no pedido de G4, o que ficou de fora.

## 1. Integração em PostgreSQL temporário

O usuário não precisa preparar nada, e o assistente não lê o `.env`:

```bash
scripts/governanca/pg-temp.sh start <pasta temporária> <projeto>
. <pasta temporária>/env.sh     # PGTEMP_APP_URL e PGTEMP_MIGRATE_URL
# ligue essas URLs às variáveis de teste do projeto e rode a suíte
scripts/governanca/pg-temp.sh stop <pasta temporária>
```

- O script cria os dois usuários do baseline (`_app`, sem alterar schema, e `_migrator`), com TLS. Assim o teste também pega permissão esquecida na migração.
- Teste que depende de variável ausente deve aparecer como SKIP. Leia a saída: "ok" com testes pulados não é prova.
- Isto não atualiza o banco do dono. Se houver migração, diga a ele o comando exato e o que quebra se não rodar.
- Desligue o banco no fim.

O antivírus segue o mesmo caminho: `scripts/governanca/clamav.sh start <pasta temporária> minima` sobe um ClamAV de verdade, que só reconhece o EICAR. **Nunca use malware real.** O EICAR fica dividido no código, para o antivírus do computador não apagar o teste.

## 2. Migração

1. Aplique as migrações até a versão anterior e carregue os dados de exemplo.
2. Guarde o schema (`pg-temp.sh schema`) e a contagem e uma amostra das tabelas afetadas.
3. Aplique a ida: os dados antigos continuam iguais e o sistema abre registros antigos.
4. Aplique a volta: o schema é idêntico ao guardado (`diff` vazio).
5. Escreva o que a volta **não** recupera (coluna apagada, pessoa excluída).

No Gate 3, junto com o SQL, explique em duas ou três frases simples o que muda e o que se perde. O dono pode aprovar pelo celular, sem ler o SQL; se for assim, registre.

## 3. Acesso

- **Todas as rotas.** O teste lê as rotas do código, em vez de uma lista escrita à mão, e falha quando surge rota nova sem expectativa. Para cada uma: sem login, com cada papel, sem CSRF e com CSRF de outra sessão.
- **Objeto alheio.** Item de um registro pelo endereço de outro. Resposta para "sem acesso" igual à de "não existe": status, corpo e, na medida do possível, tempo.
- **Caminhos indiretos.** Lista, busca, contadores, exportação, anexo, histórico, alerta e e-mail. Procure o título do registro restrito em cada um.
- **Mudança de acesso.** Papel retirado e pessoa desativada valem na próxima requisição, com a sessão aberta.
- **Recusa registrada.** Toda negação gera evento, sem dado pessoal.
- **O teste prova algo?** Desligue a regra, veja o teste falhar, religue. Um teste de permissão pode passar pelo motivo errado, como receber 404 de um registro que não existe.

## 4. Estado e concorrência

- Duas decisões ao mesmo tempo sobre o mesmo pedido: só uma vale.
- Formulário aberto em duas abas: a segunda recebe aviso de conflito e não sobrescreve.
- Excluir uma pessoa enquanto ela recebe trabalho.
- Teste que depende da hora ou do fuso: fixe o relógio. Cuide da virada do dia.
- Nada com efeito colateral fora da transação sem isso estar escrito no plano.

## 5. Ataque ao servidor (OWASP Top 10 web)

Só contra o servidor de teste local, com dados sintéticos. Registre em `docs/governance/owasp-web.md`. Além da lista do OWASP, confira estes pontos, que já passaram despercebidos:

- Parâmetro de retorno (`next=`) com tabulação, quebra de linha, `//` e `\`: pode levar a outro site.
- Pasta de arquivos estáticos mostrando a lista de arquivos.
- Cabeçalho HSTS ausente.
- Planilha exportada com campo que começa por `=`, `+`, `-` ou `@` (vira fórmula).
- Bloqueio de login só por conta: permite testar muitas contas e também travar alguém de propósito.
- Upload: tipo real do arquivo, tamanho, nome malicioso, download como anexo.
- Banco desligado, corpo enorme e id inválido: erro sem detalhe interno, e o sistema volta sozinho.
- Linguagem ou biblioteca em versão com falha conhecida.

Cada falha corrigida ganha teste de regressão. Guarde o script de ataque no repositório, para repetir na próxima fase.

## 6. Telas

```bash
MEDIR_COOKIE='<cookie de sessão de teste>' scripts/governanca/medir-telas.py --idioma pt-BR --captura <pasta temporária> http://localhost:8080 / /outra-tela
```

Repita com `en-US`. Se o projeto guarda o idioma em cookie, inclua-o em `MEDIR_COOKIE`. Tela que redireciona aparece como "NÃO MEDIDA", e não como aprovada.

## 7. Atualização da demonstração

Se existe uma demonstração que grava dados no navegador, ensaie numa cópia local: abra a versão antiga, grave algo, troque pela nova e confira que o dado continua lá.
