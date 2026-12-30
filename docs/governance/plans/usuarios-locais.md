# Plano: usuários dentro do PCT

Origem: pedido do dono em 2026-12-27 (`docs/spec.md`, "Usuários dentro do PCT"). Gates 1 a 4 pré-aprovados por ele até o merge, na mesma branch e no mesmo pull request.

## Desenho

- **Um fato só decide o modo de entrada:** existe configuração de login corporativo ativa, ou não. Não há outra chave que possa ficar em desacordo.
- **Conta:** a pessoa e a conta são as mesmas nos dois modos. O usuário local é uma conta de pessoa com senha.
- **Perfis:** os mesmos quatro grupos do Entra, marcados na ficha. Nada de permissão direta ao usuário.
- **Concorrência:** cadastro, perfis e senha seguram a mesma trava da ativação do login corporativo. Nenhuma senha nova escapa de ser apagada. O login só abre sessão se a senha conferida ainda valer.

| Rota | Permissão | O que faz |
| --- | --- | --- |
| `GET /pessoas/nova`, `POST /pessoas` | `acesso.gerir` | Cadastra e mostra a senha provisória |
| `POST /pessoas/{id}/perfis` | `acesso.gerir` | Troca os perfis |
| `POST /pessoas/{id}/senha` | `acesso.gerir` | Gera outra senha provisória |
| `POST /pessoas/{id}` | `pessoas.gerir` | Sem login corporativo, também muda nome, e-mail e departamento |

## Migração 011

- **Ida:** a conta de uma pessoa pode ter senha, e a senha provisória ganha prazo. Nenhum dado existente muda.
- **Volta:** recusada enquanto houver usuário com senha, porque a versão anterior não saberia guardá-la e a pessoa ficaria sem acesso.

## Casos de borda

E-mail repetido, provisória vencida, pessoa desligada, pessoa sem perfil, alguém agindo sobre si mesmo, ativação durante um login, primeira sincronização com muitos usuários locais fora do Entra (não conta como sumiço em massa).

## Fora do escopo, a oferecer

Importar usuários por planilha, desligar o login corporativo pela tela, segundo fator para usuários locais (feito depois, em `segundo-fator.md`) e envio de e-mail sem Microsoft 365.
