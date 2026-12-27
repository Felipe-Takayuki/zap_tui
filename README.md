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
│   ├── config/
│   │   └── config.go                # Flags de inicialização e configurações
│   ├── db/
│   │   ├── models.go                # Modelos de dados locais (Chat, Message)
│   │   ├── store.go                 # Gerenciamento SQLite local com WAL
│   │   └── store_test.go            # Testes de persistência
│   ├── media/
│   │   ├── cache.go                 # Cache local persistente de mídias
│   │   ├── webp.go                  # Decodificação de WebP (figurinhas estáticas/animadas)
│   │   ├── thumbnail.go             # Renderização de miniaturas ANSI TrueColor half-block
│   │   └── opener.go                # Abertura isolada em visualizador/player externo
│   ├── whatsapp/
│   │   ├── client.go                # Gerenciador de conexão whatsmeow e envio
│   │   ├── events.go                # Tipos de mensagens desacopladas para a UI
│   │   ├── logger.go                # Logger em arquivo (evita poluir o stdout)
│   │   ├── qr.go                    # Formatador de QR Code em blocos ANSI
│   │   └── client_test.go           # Testes unitários de parsing de JID/telefone
│   └── ui/
│       ├── model.go                 # Modelo central do Bubble Tea (Update/View)
│       ├── styles/
│       │   ├── styles.go            # Estilos Lipgloss dinâmicos e gerenciamento de tema
│       │   ├── palette.go           # Paletas de cores, presets e cálculo de contraste WCAG
│       │   └── system_detect.go     # Detecção automática do tema do sistema e hot-reload
│       ├── components/
│       │   ├── header.go            # Barra superior (status de conexão e usuário)
│       │   ├── footer.go            # Rodapé com legenda de atalhos
│       │   ├── chat_list.go         # Coluna lateral com resumo de conversas e badges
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
| `Tab` | Alterna o foco sequencialmente: **Lista de Conversas** ➔ **Campo de Mensagem** ➔ **Histórico** |
| `Shift + Tab` | Alterna o foco na ordem inversa |
| `←` / `→` ou `h` / `l` | Alterna entre as 4 abas (**Contatos**, **Grupos**, **Todos**, **Arquivados**) |
| `1`, `2`, `3`, `4` | Pula diretamente para a aba **1: Contatos**, **2: Grupos**, **3: Todos** ou **4: Arquivados** |
| `↑` / `↓` ou `k` / `j` | Navega entre as conversas (na lista) ou rola o histórico (nas mensagens; ao atingir o topo, recarrega mensagens anteriores) |
| `r` | No histórico de mensagens: recarrega mensagens anteriores (do SQLite local e sob demanda do celular) |
| `Enter` | Na lista: abre a conversa selecionada. No histórico (`FocusMessages`): `↑`/`↓` destaca mensagens e `Enter` inicia uma resposta citada. No campo de texto: envia a mensagem ou comando |
| `o`, `Espaço` ou `v` | No histórico (`FocusMessages`): baixa (se ainda não estiver em cache) e abre a imagem, figurinha ou vídeo selecionado no visualizador externo |
| `Alt + Enter` ou `Ctrl + J` | Insere uma quebra de linha manual no campo de mensagem |
| `Ctrl + V` / `Ctrl + Shift + V` | Cola texto da área de transferência preservando quebras de linha (foca automaticamente o campo de mensagem ou cola na busca se ela estiver ativa) |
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
| `/r [N|r] [msg]` (ou `/reply`, `/responder`) | Responde citando a última mensagem (`/r`), a N-ésima mais recente (`/r 2`) ou a última recebida (`/r r`), opcionalmente já enviando `[msg]` | `/r Olá!` ou `/r 2 concordo` ou `/r r` |
| `/cancel` ou `/cancelar` | Cancela o modo de resposta citada ativo | `/cancel` |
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

