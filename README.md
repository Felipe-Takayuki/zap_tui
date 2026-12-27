# 📱 ZAP TUI - Terminal User Interface para WhatsApp

Aplicação de terminal (TUI) em Go para utilização do WhatsApp via terminal, integrando a biblioteca [`go.mau.fi/whatsmeow`](https://github.com/tulir/whatsmeow) com o framework [`Bubble Tea`](https://github.com/charmbracelet/bubbletea) e estilização moderna via [`Lipgloss`](https://github.com/charmbracelet/lipgloss).

---

## 🛠️ Tecnologias Utilizadas

- **Linguagem**: Go (Go Modules, compatível com 1.21+)
- **WhatsApp Engine**: [`go.mau.fi/whatsmeow`](https://github.com/tulir/whatsmeow)
- **Banco de Dados Local**: SQLite CGO-free via [`modernc.org/sqlite`](https://gitlab.com/cznic/sqlite)
- **Framework TUI**: Charm CLI ([`bubbletea`](https://github.com/charmbracelet/bubbletea), [`bubbles`](https://github.com/charmbracelet/bubbles), [`lipgloss`](https://github.com/charmbracelet/lipgloss))
- **Renderização de QR Code**: ANSI Half-blocks via [`github.com/mdp/qrterminal/v3`](https://github.com/mdp/qrterminal)

---

## 📐 Arquitetura do Projeto

O projeto adota uma separação estrita entre a camada de rede/protocolo e a camada de renderização, garantindo que não ocorram *race conditions* de concorrência:

```
┌─────────────────────────────────┐
│     whatsmeow Event Handler     │ (Goroutines internas de rede)
└────────────────┬────────────────┘
                 │
                 │ Thread-safe via tea.Program.Send(Msg)
                 ▼
┌─────────────────────────────────┐
│     Bubble Tea Update Loop      │ (Execução serial/síncrona na goroutine da TUI)
└────────────────┬────────────────┘
                 │
                 ▼
┌─────────────────────────────────┐
│         SQLite Storage          │ (WAL Mode: sessão whatsmeow + mensagens locais)
└─────────────────────────────────┘
```

### Estrutura de Diretórios
```
zap_tui/
├── cmd/
│   └── zap_tui/
│       └── main.go                  # Ponto de entrada e bootstrap da aplicação
├── internal/
│   ├── clipboard/
│   │   ├── clipboard.go             # Leitura/escrita de texto na área de transferência
│   │   └── image.go                 # Leitura de imagens/screenshots da área de transferência
│   ├── config/
│   │   └── config.go                # Flags de inicialização e configurações
│   ├── db/
│   │   ├── models.go                # Modelos de dados locais (Chat, Message)
│   │   ├── store.go                 # Gerenciamento SQLite local com WAL
│   │   └── store_test.go            # Testes de persistência
│   ├── media/
│   │   ├── args.go                  # Parsing de caminhos, legendas, ~/, aspas e file://
│   │   ├── cache.go                 # Cache local persistente de mídias
│   │   ├── webp.go                  # Decodificação de WebP (figurinhas estáticas/animadas)
│   │   ├── prepare.go               # Conversão e preparação de imagens, figurinhas, vídeos e GIFs
│   │   ├── thumbnail.go             # Renderização de miniaturas ANSI TrueColor half-block
│   │   └── opener.go                # Abertura isolada em visualizador/player externo
│   ├── whatsapp/
│   │   ├── client.go                # Gerenciador de conexão whatsmeow e envio
│   │   ├── media_send.go            # Upload e envio de imagens, figurinhas, vídeos e GIFs
│   │   ├── events.go                # Tipos de mensagens desacopladas para a UI
│   │   ├── logger.go                # Logger em arquivo (evita poluir o stdout)
│   │   ├── qr.go                    # Formatador de QR Code em blocos ANSI
│   │   └── client_test.go           # Testes unitários de parsing de JID/telefone
│   └── ui/
│       ├── model.go                 # Modelo central do Bubble Tea (Update/View)
│       ├── media_send.go            # Fluxo de anexo pendente, seletor e envio de mídias
│       ├── styles/
│       │   ├── styles.go            # Estilos Lipgloss dinâmicos e gerenciamento de tema
│       │   ├── palette.go           # Paletas de cores, presets e cálculo de contraste WCAG
│       │   └── system_detect.go     # Detecção automática do tema do sistema e hot-reload
│       ├── components/
│       │   ├── header.go            # Barra superior (status de conexão e usuário)
│       │   ├── footer.go            # Rodapé com legenda de atalhos
│       │   ├── chat_list.go         # Coluna lateral com resumo de conversas e badges
│       │   ├── media_picker.go      # Seletor interativo de arquivos de mídia na TUI
│       │   └── message_view.go      # Renderizador de balões de mensagens (enviadas/recebidas)
│       └── views/
│           ├── qr_view.go           # Tela de autenticação por QR Code
│           └── chat_view.go         # Layout principal dividido (split 2 colunas)
├── go.mod
├── go.sum
└── README.md
```

---

## 🚀 Como Executar

### 1. Pré-requisitos
- Go 1.21 ou superior instalado.
- Terminal compatível com caracteres Unicode e cores ANSI (ex: Kitty, Alacritty, WezTerm, iTerm2, GNOME Terminal, Windows Terminal).
- Dependências opcionais do sistema:
  - **`ffmpeg` / `ffprobe`** (opcional): recomendado para geração de miniaturas e duração de vídeos, envio de GIFs (conversão automática `.gif` → `.mp4`) e conversão automática de PNG/JPEG/GIF/MP4 para figurinhas WebP 512×512 (figurinhas `.webp` já prontas funcionam sem ferramentas externas).
  - **`wl-paste`** (Wayland) ou **`xclip`** (X11) / **`pngpaste`** (macOS) (opcional): para colar prints/imagens diretamente da área de transferência (`Ctrl+V` / `/clip`).

### 2. Clonar ou Acessar o Repositório
```bash
cd zap_tui
```

### 3. Baixar Dependências
```bash
go mod tidy
```

### 4. Executar os Testes
```bash
go test ./...
```

### 5. Compilar e Executar
```bash
# Execução direta:
go run ./cmd/zap_tui

# Ou compilar o binário:
go build -o zap_tui ./cmd/zap_tui
./zap_tui
```

#### Flags Disponíveis:
- `-db <caminho>`: Caminho do arquivo SQLite (padrão: `~/.zap_tui/session.db`).
- `-media-dir <caminho>`: Diretório de cache local de mídias baixadas sob demanda (padrão: `~/.zap_tui/media`).
- `-log <caminho>`: Gravar logs de rede do WhatsApp em um arquivo texto (ex: `-log zap.log`).
- `-theme <modo>`: Define o tema inicial (`system` padrão com detecção automática + hot-reload, `whatsapp`, `whatsapp-light` ou nome de tema Omarchy).
- `-debug`: Ativa logs detalhados de depuração.

---

## ✨ Recursos e Funcionalidades

- **🎨 Adaptação Automática ao Tema do Sistema (com Hot-Reload)**:
  - Detecta automaticamente a paleta ativa do sistema em ordem de prioridade: `ZAP_THEME_FILE`, **Omarchy** (`~/.config/omarchy/current/colors.sh`), **Alacritty** (`~/.config/alacritty/theme.toml`), **Pywal** (`~/.cache/wal/colors.json`), **GTK 4/3** (`gtk.css`) e fallback Dark/Light do terminal.
  - Atualiza automaticamente toda a interface (bordas, abas, badges, balões, citações e transparência de figurinhas inline) em tempo real quando o tema do sistema muda, sem precisar reiniciar o `zap_tui`.
  - Cálculo automático de contraste WCAG para manter legibilidade em qualquer paleta clara ou escura.
- **🗂️ Abas na Barra Lateral**:
  - Filtre rapidamente entre **Contatos** (1 a 1), **Grupos**, **Todos** e **Arquivados** com contadores numéricos atualizados dinamicamente.
- **🔍 Busca Interativa de Contatos por Nome**:
  - Filtragem em tempo real na barra lateral com `/` ou `Ctrl + F`, ignorando maiúsculas e acentos, pesquisando tanto conversas existentes quanto toda a agenda sincronizada do WhatsApp e grupos.
- **🖼️ Visualização de Imagens, Figurinhas e Vídeos**:
  - Miniaturas coloridas inline (ANSI TrueColor half-block) renderizadas diretamente dentro dos balões de conversa, com transparência alfa integrada para figurinhas.
  - Download sob demanda com cache persistente em `~/.zap_tui/media/`.
  - Abertura isolada em visualizador/player externo (`feh`/`imv`/`xdg-open` para imagens e figurinhas estáticas; `mpv`/`ffplay`/`xdg-open` com loop para figurinhas animadas, GIFs e vídeos; personalizável via `ZAP_IMAGE_VIEWER` e `ZAP_VIDEO_PLAYER`).
- **📤 Envio de Imagens, Figurinhas e Vídeos/GIFs**:
  - Envio direto por comandos (`/img`, `/sticker`, `/video`, `/gif`, `/attach`, `/clip`) com suporte a legendas, respostas citadas, caminhos com espaços/aspas, `~/` e arrastar-e-soltar (`file://`).
  - Seletor interativo de arquivos na TUI (`Ctrl+O` ou comandos sem caminho) e banner de anexo pendente com alternância de tipo (`Ctrl+T` entre Foto, Figurinha, Vídeo e GIF).
  - Colagem de imagens/screenshots da área de transferência via `Ctrl+V` ou `/clip` (e `/sticker --clip`).
  - Conversão automática para figurinhas WebP 512×512 (estáticas ou animadas), inclusive convertendo mídias recebidas na conversa com `/sticker r` ou `/sticker <N>`.
  - Autocomplete de caminhos com `Tab` ao digitar comandos de mídia e salvamento automático no cache local para prévia ANSI imediata.
- **📋 Cópia e Colagem de Mensagens (Multilinha)**:
  - Seleção nativa com o mouse liberada no terminal, comando `/copy [N|r]` para copiar o texto limpo de mensagens para a área de transferência (Wayland/X11/macOS/Windows/OSC52), e colagem via `Ctrl + V` ou `Ctrl + Shift + V` preservando múltiplas linhas.
- **↩️ Respostas Citadas (Quoted Replies)**:
  - Seleção visual de balões no histórico (`Tab` → `↑`/`↓` → `Enter`) para responder diretamente a qualquer mensagem.
  - Banner `"Respondendo a..."` exibido acima do campo de texto enquanto o modo de resposta estiver ativo.
  - Comando rápido `/r [N|r] [msg]` para responder sem sair do campo de mensagem.
  - Exibição de citações estilo WhatsApp Web tanto em mensagens enviadas quanto recebidas.
- **💬 Visual Idêntico ao WhatsApp Web**:
  - Balões de conversa compactos e dimensionados dinamicamente ao redor do texto.
  - Mensagens enviadas em verde escuro (`#005C4B`) à direita e mensagens recebidas em ardósia escuro (`#202C33`) à esquerda.
  - Identificação de participantes de grupos com cores distintas e cabeçalho exibido apenas no primeiro balão do turno.
  - Confirmação de leitura autêntica: tiques azuis duplos (`✓✓`) para lidas e cinzas para enviadas/entregues.
  - Separador de datas em chips arredondados centralizados (`Hoje`, `Ontem`, `DD/MM/AAAA`).
- **🔗 Unificação Automática de Contatos (`@lid` e `@s.whatsapp.net`)**:
  - O protocolo multi-device do WhatsApp divide identificadores entre LIDs e números de telefone. O ZAP TUI unifica automaticamente todas as mensagens e conversas duplicadas, priorizando o nome salvo da agenda telefônica.
- **🛡️ Filtragem Inteligente e Arquivamento**:
  - Conversas arquivadas (`is_archived = 1`) são organizadas em uma aba dedicada (**Arquivados**) e ocultadas das abas ativas, enquanto números desconhecidos sem nome salvo permanecem filtrados.
- **⚡ Cache e Concorrência Thread-Safe**:
  - Otimizações de renderização in-memory a 60 FPS, transações atômicas com SQLite WAL e carregamento assíncrono de histórico.

---

## ⌨️ Navegação e Atalhos

### Teclado
| Tecla | Ação |
|---|---|
| `Tab` | Alterna o foco sequencialmente: **Lista de Conversas** ➔ **Campo de Mensagem** ➔ **Histórico**. Quando o campo inicia com comando de mídia (`/img `, `/sticker `, `/video `, `/attach `, etc.), faz autocomplete de caminhos |
| `Shift + Tab` | Alterna o foco na ordem inversa |
| `←` / `→` ou `h` / `l` | Alterna entre as 4 abas (**Contatos**, **Grupos**, **Todos**, **Arquivados**) |
| `1`, `2`, `3`, `4` | Pula diretamente para a aba **1: Contatos**, **2: Grupos**, **3: Todos** ou **4: Arquivados** |
| `↑` / `↓` ou `k` / `j` | Navega entre as conversas (na lista) ou rola o histórico (nas mensagens; ao atingir o topo, recarrega mensagens anteriores) |
| `r` | No histórico de mensagens: recarrega mensagens anteriores (do SQLite local e sob demanda do celular) |
| `Enter` | Na lista: abre a conversa selecionada. No histórico (`FocusMessages`): `↑`/`↓` destaca mensagens e `Enter` inicia uma resposta citada. No campo de texto: envia a mensagem ou comando |
| `o`, `Espaço` ou `v` | No histórico (`FocusMessages`): baixa (se ainda não estiver em cache) e abre a imagem, figurinha ou vídeo selecionado no visualizador externo |
| `Ctrl + O` | Abre o seletor interativo de arquivos de mídia (no seletor: `↑`/`↓` navega, `Enter` abre pasta/anexa, `Backspace`/`←` sobe nível, `t` alterna modo, `.` ocultos, `Esc` fecha) |
| `Ctrl + T` | Quando há anexo pendente no campo de mensagem, alterna o modo de envio (`Foto` ⇄ `Figurinha` ou `Vídeo` ⇄ `GIF` ⇄ `Figurinha`) |
| `Alt + Enter` ou `Ctrl + J` | Insere uma quebra de linha manual no campo de mensagem |
| `Ctrl + V` / `Ctrl + Shift + V` | Cola texto (preservando quebras de linha) ou imagens/screenshots da área de transferência como anexo pendente (foca automaticamente o campo de mensagem ou cola na busca se ela estiver ativa) |
| `/` (na lista ou histórico) / `Ctrl + F` (global) | Abre a barra de busca interativa de contatos por nome na barra lateral |
| `Esc` | Cancela o modo resposta quando ativo, limpa/fecha a busca ou retorna o foco diretamente para a lista de conversas |
| `Ctrl + R` | Reconecta manualmente o WebSocket do WhatsApp (ou gera novo QR Code na tela de login) |
| `Ctrl + C` | Encerramento seguro da aplicação (fecha conexão e sincroniza o SQLite) |

### Comandos de Texto (Slash Commands)
| Comando | Descrição | Exemplo |
|---|---|---|
| `/find <termo>` ou `/s <termo>` | Busca em toda a agenda sincronizada e conversas (ignorando acentos); abre direto se houver correspondência única ou filtra na barra lateral quando há múltiplos resultados | `/find João` ou `/s Dev` |
| `/archive` ou `/arquivar` | Arquiva a conversa ativa no terminal e sincroniza com o WhatsApp | `/archive` |
| `/unarchive` ou `/desarquivar` | Desarquiva a conversa ativa no terminal e sincroniza com o WhatsApp | `/unarchive` |
| `/to <número> <mensagem>` | Envia mensagem diretamente para qualquer número com DDI e DDD | `/to 5511999998888 Olá!` |
| `/new <número> [nome]` | Inicia ou abre uma conversa com o número informado | `/new 5511988887777 Maria` |
| `/name <novo nome>` | Define um apelido/nome personalizado para a conversa ativa | `/name Paul Fatec` |
| `/copy [N|r]` ou `/cp [N|r]` | Copia o texto limpo da última mensagem (`/copy`), da N-ésima mais recente (`/copy 2`) ou da última recebida (`/copy r`) | `/copy` ou `/copy 2` ou `/copy r` |
| `/ver [N|r]` (ou `/open`, `/abrir`, `/view`, `/media`) | Abre a última mídia da conversa (`/ver`), a última mídia recebida (`/ver r`) ou a N-ésima mensagem mais recente (`/ver 2`) no visualizador externo | `/ver` ou `/ver r` ou `/ver 2` |
| `/img [caminho\|clip] [legenda]` (ou `/image`, `/foto`, `/photo`) | Envia uma imagem do disco ou da área de transferência (`clip`), ou abre o seletor interativo se omitido o caminho | `/img ~/foto.png Olha isso` |
| `/sticker [caminho\|clip\|N\|r]` (ou `/fig`, `/figurinha`, `/stk`) | Envia uma figurinha WebP 512×512 (convertendo PNG/JPEG/GIF/MP4 automaticamente), da área de transferência (`clip`) ou de uma mídia recebida na conversa (`r`/`N`) | `/sticker ~/meme.png` ou `/sticker r` |
| `/video [caminho] [legenda]` (ou `/vid`) | Envia um vídeo com suporte a legenda e resposta citada, ou abre o seletor interativo se omitido o caminho | `/video ~/clipe.mp4 Confira` |
| `/gif [caminho] [legenda]` | Envia um GIF animado (convertendo `.gif` → `.mp4` automaticamente quando `ffmpeg` estiver disponível) | `/gif ~/reacao.gif` |
| `/attach [caminho\|clip] [legenda]` (ou `/send`, `/enviar`, `/anexar`) | Anexa/envia mídia detectando automaticamente o tipo pelo arquivo ou abre o seletor interativo se omitido o caminho | `/attach ~/Downloads/foto.jpg` |
| `/clip [legenda]` (ou `/colar-midia`) | Envia a imagem/screenshot atual da área de transferência com legenda opcional | `/clip Print do erro` |
| `/r [N|r] [msg]` (ou `/reply`, `/responder`) | Responde citando a última mensagem (`/r`), a N-ésima mais recente (`/r 2`) ou a última recebida (`/r r`), opcionalmente já enviando `[msg]` | `/r Olá!` ou `/r 2 concordo` ou `/r r` |
| `/cancel` ou `/cancelar` | Cancela o modo de resposta citada e/ou o anexo pendente ativo | `/cancel` |
| `/more`, `/load` ou `/reload` | Carrega mensagens anteriores do histórico local e, ao atingir o limite local, solicita automaticamente mensagens mais antigas ao celular via WhatsApp (`ON_DEMAND`) | `/more` ou `/reload` |
| `/reconnect` ou `/reconectar` | Força a reconexão do WebSocket com os servidores do WhatsApp | `/reconnect` |
| `/theme [system\|whatsapp\|whatsapp-light\|list\|<nome>]` ou `/tema` | Consulta o tema atual, lista os temas disponíveis ou alterna entre o acompanhamento automático do sistema, presets clássicos do WhatsApp e temas instalados do Omarchy | `/theme system` ou `/theme list` |
| `/help` ou `/ajuda` | Exibe a lista rápida de comandos na barra de status | `/help` |
| `/clear` | Limpa avisos e restabelece a mensagem de status da barra inferior | `/clear` |
| `//<texto>` | Envia um texto que começa literalmente com barra | `//comando de bot` |

---

## 🔒 Armazenamento de Sessão

A sessão é armazenada localmente em um banco de dados SQLite sem necessidade de compilação CGO (`modernc.org/sqlite`).
- Na **primeira execução**, um QR Code será renderizado na tela. Basta abrir o WhatsApp no seu smartphone (`Aparelhos conectados > Conectar um aparelho`) e escanear o terminal.
- Nas **execuções seguintes**, a aplicação reconhece automaticamente a sessão salva e conecta imediatamente sem necessidade de novo escaneamento.

