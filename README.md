# OoT Companion

Companion de segunda tela para o **Ocarina of Time remake (Switch 2) rodando no Hookshot**, no navegador. Mostra o que já foi pego e o que falta: pedaços e contêineres de coração, Gold Skulltulas, feijões, Grandes Fadas, dungeons, grutas e fontes de fadas (e as outras categorias dos 100%, liga/desliga na engrenagem).

Um binário Go, só biblioteca padrão, com a página (HTML + JS + CSS sem framework) e os dados embutidos. Nunca escreve no jogo nem nos saves.

## Como ele lê o progresso

1. **Saves** (sempre): segue o `progress.sav` mais novo (`~/.local/share/hookshot/save/<id>/slot_*`) e atualiza a página na hora em que o jogo salva.
2. **Memória do jogo, ao vivo** (quando o companion abre o jogo): lê as tabelas de progresso direto da memória, a cada 0,5 s, só leitura (`/proc/<pid>/mem`, aberto como somente leitura). Pegou um coração, a página marca em menos de um segundo, sem esperar o save.

Por que ele abre o jogo: no CachyOS (Yama `ptrace_scope = 1`) um programa só pode ler a memória dos processos que ele mesmo iniciou. Abrindo o jogo pelo companion, nada precisa ser mudado no sistema. O jogo roda no próprio grupo de processos: fechar o companion não fecha o jogo.

A memória só é usada quando concorda com o save mais novo (mesmo jogo, mesmo arquivo); na tela de título ou em outro arquivo, a página mostra o save. Ao fechar o jogo, volta para o save.

## Uso

```bash
./oot-companion -game ~/Games/Hookshot            # pasta do jogo (ou o binário/AppImage)
# abra http://127.0.0.1:8787 e clique em ⚙ > "Start the game"
./oot-companion -launch                           # ou já abre o jogo ao iniciar
./oot-companion -lan                              # também na rede local (celular/tablet)
```

| Opção | |
|---|---|
| `-game <pasta ou binário>` | o Hookshot (salvo para a próxima vez; também dá para definir na página) |
| `-saves <pasta>` | a pasta com `slot_00`, `slot_01`… (padrão: encontrada sozinha) |
| `-listen <endereço>` | padrão `127.0.0.1:8787` |
| `-lan` | escuta em `0.0.0.0` (rede local) |
| `-launch` | abre o jogo ao iniciar |
| `-remote-control` | deixa outras máquinas abrirem o jogo e mudarem a configuração (marcar itens à mão sempre é permitido) |

Configuração em `~/.config/oot-companion/` (`config.json`, `manual.json` com o que foi marcado à mão, `game.log` com a saída do jogo).

## Na página

- **Missing only**: só o que falta. **By area**: agrupa por região. Busca por nome, região ou descrição.
- Itens que o jogo não informa (grutas, fontes de fadas, linhas sem regra no mapeamento) são marcados à mão com um clique; a marcação fica no servidor e vale para todos os navegadores.
- **Recent changes**: as flags que o jogo acabou de mudar, com a área. Serve para descobrir a flag de uma gruta: entre nela, veja o que mudou e adicione uma regra para o id dela em `data/save-mapping.json`.

## Limitações (honestas)

- **Leitura da memória no Linux ainda não foi testada com o jogo de verdade.** O formato das tabelas vem do Boomerang (testado no Windows); o teste automático usa um "jogo falso" que monta as mesmas tabelas na memória dele, e o companion o encontra pelo mesmo caminho (`/proc/<pid>/mem`, com `ptrace_scope = 1`). Se o Hookshot do Linux guardar as tabelas de outro jeito, a página continua funcionando pelos saves.
- **Grutas e fontes de fadas** são listas do N64 marcadas à mão (`data/extra.json`); o remake pode ter mudado algumas.
- Contêineres de coração e alguns outros itens não têm regra fixa no mapeamento (o Boomerang os identifica por aprendizado); aparecem com `·` e podem ser marcados à mão.
- Só Linux.

## Desenvolvimento

```bash
go vet ./... && go test ./...      # inclui o teste de ponta a ponta com o jogo falso
CGO_ENABLED=0 GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/oot-companion .
```

## Créditos

O checklist, o mapeamento do save (`data/checklist.json`, `data/save-mapping.json`, `data/descriptions.json`) e o formato do save e da memória vêm do [Boomerang Tracker](https://github.com/LucieTheFool/boomerang-tracker) (MIT, `data/BOOMERANG-LICENSE`). O parser, as regras e a leitura da memória são portes em Go do código dele.
