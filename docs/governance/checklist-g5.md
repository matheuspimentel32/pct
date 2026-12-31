# O que falta para o Gate 5: pct

Lista viva. Tudo que for aceito só para o teste, ou adiado, entra aqui na hora, com o arquivo ou o plano de origem. Por decisão do dono em 2026-12-31, os itens abertos ficam com a empresa que for implantar o PCT. Item só é marcado com evidência.

**Revisão humana**
- [ ] Revisão por outra pessoa do código de autenticação, autorização e SQL: `internal/web/{sso,sessao,acesso,usuarios,segundo_fator,rotas,rotas_lista}.go`, `internal/entra`, `internal/seguranca`, `internal/banco/sql`. A IA releu esses arquivos em 2026-12-31, sem achar falha grave; isso não substitui a revisão. Dois pontos achados, já decididos:
  - [x] Limite de tentativas na troca de senha: 10 erros e 15 minutos por padrão, configurável no painel (`plans/limite-troca-senha.md`)
  - [x] A senha provisória da root, gerada por `pct root`, continua sem vencer, por decisão do dono em 2026-12-31. Risco aceito: provisória não usada vale até ser trocada
- [ ] Exceção dos Gates 1 a 4 pré-aprovados (`gate-log.md`) revista no pull request
- [x] Suposições 1 a 93 de `spec.md` respondidas ou aceitas pelo dono em 2026-12-30 (`gate-log.md`)
- [x] Dependências G2 confirmadas pelo dono em 2026-12-30 (`gate-log.md`)

**Microsoft**
- [ ] Login real pelo SSO, com MFA, em um tenant de teste
- [ ] Sincronização e e-mail reais; `Mail.Send` restrito à caixa remetente
- [ ] Relatório de presença real exportado do Teams. O leitor foi feito pela documentação e por exemplos sintéticos
- [ ] Conta root com a senha em cofre, alerta de uso e teste periódico. **Sem segundo fator, por decisão do dono (2026-12-30):** ela tem todas as permissões e só tem senha, então esses controles são os que restam
- [ ] Alerta no SIEM para `root.redefinir`. Corrigido em 2026-12-31: a senha da root não é redefinida pela tela, só por `pct root`, por quem tem acesso ao servidor. O PCT já envia o registro
- [ ] Empresa sem SSO: segundo fator conferido com celular e aplicativo reais (`plans/segundo-fator.md`). O controle existe; o QR code só foi lido por programa
- [ ] Relógio do servidor sincronizado: com mais de 30 segundos de diferença, os códigos podem falhar
- [ ] Empresa sem SSO: alerta no SIEM para `senha.redefinir`, `fator.redefinir` e `usuario.perfis`, porque quem administra pode entrar no lugar de outra pessoa
- [ ] Antes de ativar o SSO: conferir se os e-mails do PCT são iguais aos do Entra. E-mail diferente vira cadastro novo, sem o histórico

**Infraestrutura** (roteiro em `docs/aws.md`)
- [ ] HTTPS no servidor e criptografia em repouso no banco e nos arquivos
- [ ] Backup real e teste de restauração. Local: ensaiado com `scripts/local.sh ensaio`
- [ ] Monitoramento da rota de saúde
- [x] JIT do PostgreSQL desligado pelo próprio PCT na conexão (`internal/banco/banco.go`), sem ajuste no servidor. Com a CPU disputada, a tela Ciclos passou de erro 500 para 200 em 0,24 s (`plans/jit-desligado.md`)
- [ ] Envio ao SIEM real (QRadar) e alerta para `login.root`. Testado só com um SIEM fictício. Definir com quem cuida do SIEM o método: syslog com TLS ou HTTPS
- [ ] Primeiro acesso da root feito com o endereço fechado para os demais, porque a senha inicial é conhecida
- [ ] Guarda e rotação da `PCT_CHAVE`
- [ ] ClamAV instalado no servidor, com `implantacao/clamd.conf`, assinaturas atualizando e tempo do balanceador ajustado (`docs/aws.md`). Testado só neste computador

**Dados pessoais, com Privacidade**
- [ ] Usuários, logs, anexos e backups validados
- [ ] Prazo de retenção e exclusão dos dados de desligados. Hoje ficam guardados sem prazo
- [ ] Uso do resultado de phishing e aviso aos colaboradores

**Processo**
- [x] Testes e verificador de vulnerabilidades rodando a cada mudança, em CI (`.github/workflows/verificar.yml`). Execução verde em 2026-12-31, commit fe19b66, 139 testes em 3 min 15 s (`plans/ci-github.md`)
- [ ] `main` protegida no GitHub. Hoje só há trava local contra push direto. Repositório privado em conta gratuita não aceita a proteção: exige o GitHub Pro. Até lá, o CI mostra a falha, mas não impede o merge
- [ ] `owasp-web.md` repetido no ambiente final
- [x] `owasp-checklist.md` conferido nas páginas oficiais em 2026-12-31: nomes iguais, e a lista de LLM ganhou uma edição 2026, já relacionada no arquivo. A coluna "Conferido no G5" continua para o dono
- [ ] Telas conferidas num celular e numa TV reais. Medidas só no Chrome, em 7 tamanhos
