<p align="center"><img src="assets/logo.png" width="160" alt="OoT Companion"></p>

<h1 align="center">OoT Companion</h1>

<p align="center">Companion de segunda tela para os 100% de <b>The Legend of Zelda: Ocarina of Time</b> (o remake do Switch 2) jogado no PC pelo <b>Hookshot</b>.<br>
Mostra o que você já pegou e o que falta, lido dos seus saves e, ao vivo, do jogo aberto.</p>

<p align="center"><a href="README.md">🇺🇸 Read in English</a></p>

---

- **Todas as categorias dos 100%**: pedaços e recipientes de coração, Skulltulas Douradas, feijões mágicos, Grandes Fadas, masmorras, grutas e fontes de fadas, canções, itens, máscaras, garrafas, sequências de troca e mais.
- **Criança / Adulto**: cada categoria separa os cards por idade, com a contagem de cada uma.
- **Janela do card**: como encontrar, dica, o que precisa, o caminho pelo mapa, a canção de teleporte e vídeos ou imagens que você anexa (links do YouTube tocam ali mesmo).
- **Ao vivo**: pegou algo no jogo, a página marca em até um segundo, sem precisar salvar.
- **Qualquer tela**: é uma página no navegador; celular e tablet também, na rede local.
- **Português do Brasil e inglês.**
- **Ícone na bandeja** para iniciar o jogo, abrir as configurações e parar.
- Um programa pequeno, nada para instalar: a página, os ícones e os dados vão dentro dele. **Nunca escreve** no jogo nem nos saves.

## Download

Baixe o pacote do seu sistema na página de **Releases**:

| Sistema | Pacote |
|---|---|
| Linux (x86-64) | `oot-companion-<versão>-linux-amd64.tar.gz` |
| Linux (ARM64) | `oot-companion-<versão>-linux-arm64.tar.gz` |
| Windows (x86-64) | `oot-companion-<versão>-windows-amd64.zip` |

O `SHA256SUMS` ao lado confere o download (`sha256sum -c SHA256SUMS`).

## Como usar

**Linux**

```bash
tar xzf oot-companion-*-linux-amd64.tar.gz
cd oot-companion-*/
./oot-companion
```

**Windows**: descompacte e dê dois cliques em `oot-companion.exe`. O Windows pode avisar que o programa é de um editor desconhecido (ele não é assinado): *Mais informações → Executar assim mesmo*.

Na primeira vez o navegador abre nas **configurações**:

- **Pasta do jogo Hookshot** (ou o próprio programa do jogo),
- **IP**: `127.0.0.1` só para este computador, `0.0.0.0` para abrir a página também no celular ou tablet,
- **Porta** (8787 por padrão),
- **Ler o jogo a cada** (1 segundo por padrão).

Depois é só clicar no botão grande **Iniciar o jogo** no topo da página. A página fica em `http://127.0.0.1:8787` (ou na porta que você escolheu); o ícone da bandeja também abre.

> **Abra o jogo pelo companion** (o botão ou o menu da bandeja) para acompanhar ao vivo. No Linux um programa só pode ler a memória dos programas que ele mesmo abriu, então assim nada precisa ser mudado no sistema. Sem isso, a página segue os saves e atualiza toda vez que o jogo salva.

### Opções

Tudo dá para configurar na página; estas são para a linha de comando:

| Opção | |
|---|---|
| `-game <pasta ou programa>` | a pasta ou o programa do Hookshot (salvo) |
| `-launch` | já abre o jogo ao iniciar |
| `-prefix "<prefixo>"` | wrappers/variáveis na frente do jogo, como a opção de inicialização da Steam: `game-performance`, `gamemoderun mangohud`, `DXVK_HUD=1 game-performance`; `%command%` marca onde entra o jogo. Salvo; `-prefix -` apaga |
| `-every <intervalo>` | de quanto em quanto tempo ler o jogo: `1s` (padrão), `30s`, `5m`… (salvo) |
| `-saves <pasta>` | a pasta dos saves (padrão: encontrada sozinha) |
| `-listen <ip:porta>` / `-lan` | onde servir a página / o mesmo em `0.0.0.0` |
| `-remote-control` | deixa outros aparelhos abrirem o jogo e mudarem as configurações |
| `-no-tray` | sem ícone na bandeja |

As configurações e o que você marcou à mão ficam em `~/.config/oot-companion/` (Windows: `%AppData%\oot-companion\`).

**Nomes em português**: seguem a tradução brasileira mais comum. Se algum estiver diferente do seu jogo, crie `~/.config/oot-companion/pt-BR.json` só com o que quer trocar e recarregue a página (as chaves são as de `web/i18n/pt-BR.json`):

```json
{ "areas": { "Lost Woods": "Bosque Perdido" },
  "labels": { "HookshotItem": "Hookshot" },
  "items": { "heart_pieces.001": { "title": "Homem no telhado" } } }
```

## Como ele lê o progresso

1. **Saves**, sempre: segue o `progress.sav` mais novo (Linux: `~/.local/share/hookshot/save/<id>/slot_*`; Windows: `user\save\<id>\slot_*` na pasta do jogo) e atualiza a página quando o jogo salva.
2. **Memória do jogo**, quando o companion abriu o jogo: lê as tabelas de progresso direto da memória, **só leitura** (Linux `/proc/<pid>/mem`, Windows `ReadProcessMemory`), a cada segundo por padrão. O jogo nunca é pausado nem "anexado". A memória só vale quando concorda com o save mais novo (mesmo jogo); na tela de título ou em outro arquivo, a página mostra o save.

## Compilar você mesmo

Precisa do [Go](https://go.dev/dl/) (a versão do `go.mod` ou mais nova). Nada de compilador C nem outras bibliotecas.

```bash
git clone <URL deste repositório> oot-companion
cd oot-companion
./run.sh                 # compila (se o código mudou) e roda; as opções vão para o companion
./build.sh               # só compila: dist/oot-companion
./build.sh --windows     # o programa do Windows, compilado no Linux: dist/oot-companion.exe
./build-release.sh       # todos os pacotes da release: dist/release/ + SHA256SUMS
```

No Windows sem Bash:

```powershell
go build -ldflags "-H windowsgui" -o oot-companion.exe ./cmd/oot-companion
```

Testes: `go vet ./... && go test ./...` (um teste de ponta a ponta abre um jogo falso e segue a memória dele; Linux).

A estrutura do código está no [README em inglês](README.md#layout).

Release: atualize `VERSION`, faça o merge na `main` e crie a tag `vX.Y.Z`; o CI confere a tag com o `VERSION`, gera os pacotes com o `build-release.sh` e publica.

## Limites

- O suporte ao **Windows** é novo e ainda não foi testado num Windows de verdade. O formato da memória vem do Boomerang Tracker, que foi conferido no Windows; o Linux foi conferido com o jogo de verdade.
- Grutas e fontes de fadas são as listas do N64, marcadas à mão: as flags do jogo para elas ainda não foram mapeadas. Algumas outras linhas (como os recipientes de coração) não têm regra fixa e também podem ser marcadas à mão.
- O caminho no card é a rota mais curta pelo mapa de regiões, sem considerar os requisitos de cada passagem: uma direção, não uma promessa.

## Créditos e licença

O oot-companion tem licença MIT (`LICENSE`).

Ele se apoia no **[Boomerang Tracker](https://github.com/LucieTheFool/boomerang-tracker)** (MIT): o checklist, o mapeamento do save, os textos dos locais, a lógica, os ícones dos itens e os formatos do save e da memória vêm dele, e o leitor do save, as regras e a leitura da memória são portes em Go do código dele. Obrigado!

Outros avisos, os módulos Go usados e as licenças deles: `THIRD_PARTY_NOTICES.md` e `licenses/`.

The Legend of Zelda e Ocarina of Time são marcas da Nintendo. Este projeto não tem ligação com a Nintendo nem com o Hookshot, e não contém código nem arte do jogo.
