package styles

import "github.com/charmbracelet/lipgloss"

var (
	// Paleta ativa e cores derivadas para remetentes em grupo
	CurrentPalette    Palette
	GroupSenderColors []lipgloss.Color

	// Paleta de Cores (atualizada via ApplyPalette)
	ColorWhatsAppGreen lipgloss.Color
	ColorTeal          lipgloss.Color
	ColorDarkTeal      lipgloss.Color
	ColorSentBubble    lipgloss.Color
	ColorRecvBubble    lipgloss.Color
	ColorSentQuoteBg   lipgloss.Color
	ColorRecvQuoteBg   lipgloss.Color
	ColorTextPrimary   lipgloss.Color
	ColorTextMuted     lipgloss.Color
	ColorBorder        lipgloss.Color
	ColorBorderFocus   lipgloss.Color
	ColorHighlight     lipgloss.Color
	ColorOnline        lipgloss.Color
	ColorOffline       lipgloss.Color
	ColorConnecting    lipgloss.Color
	ColorBadge         lipgloss.Color

	// Estilos Globais
	AppTitleStyle         lipgloss.Style
	StatusOnlineStyle     lipgloss.Style
	StatusOfflineStyle    lipgloss.Style
	StatusConnectingStyle lipgloss.Style
	HeaderStyle           lipgloss.Style
	FooterStyle           lipgloss.Style
	ShortcutKeyStyle      lipgloss.Style

	// Estilos do Painel de Conversas (Barra Lateral Esquerda)
	ChatListPanelStyle      lipgloss.Style
	ChatListPanelFocusStyle lipgloss.Style
	ChatListHeaderStyle     lipgloss.Style
	ChatItemStyle           lipgloss.Style
	ChatItemSelectedStyle   lipgloss.Style
	ChatNameStyle           lipgloss.Style
	ChatTimeStyle           lipgloss.Style
	ChatPreviewStyle        lipgloss.Style
	BadgeStyle              lipgloss.Style

	// Estilos do Painel de Mensagens (Painel Direito)
	ChatViewPanelStyle      lipgloss.Style
	ChatViewPanelFocusStyle lipgloss.Style
	ChatViewHeaderStyle     lipgloss.Style

	// Estilos de Abas da Barra Lateral (Contatos vs Grupos)
	TabActiveStyle   lipgloss.Style
	TabInactiveStyle lipgloss.Style
	TabDividerStyle  lipgloss.Style

	// Estilos da Barra de Busca (Barra Lateral)
	SearchBarActiveStyle   lipgloss.Style
	SearchBarInactiveStyle lipgloss.Style
	SearchCountStyle       lipgloss.Style

	// Balões de Mensagens e Separação por Contato
	ContactHeaderStyle        lipgloss.Style
	YouHeaderStyle            lipgloss.Style
	DateDividerStyle          lipgloss.Style
	DateChipStyle             lipgloss.Style
	SentMessageBubble         lipgloss.Style
	RecvMessageBubble         lipgloss.Style
	MessageMetaStyle          lipgloss.Style
	MediaMetaStyle            lipgloss.Style
	TickSentStyle             lipgloss.Style
	TickDeliveredStyle        lipgloss.Style
	TickReadStyle             lipgloss.Style
	TickPendingStyle          lipgloss.Style
	QuoteBarStyle             lipgloss.Style
	QuoteAuthorStyle          lipgloss.Style
	QuoteTextStyle            lipgloss.Style
	SelectedBubbleMarkerStyle lipgloss.Style
	ReplyBannerStyle          lipgloss.Style

	// Input de Texto
	InputContainerStyle      lipgloss.Style
	InputContainerFocusStyle lipgloss.Style

	// QR Code Screen Styles
	QRBoxStyle         lipgloss.Style
	QRTitleStyle       lipgloss.Style
	QRInstructionStyle lipgloss.Style
)

func init() {
	ApplyPalette(WhatsAppDarkPalette())
}

// ApplyPalette aplica uma paleta de cores e reconstrói todos os estilos exportados.
func ApplyPalette(p Palette) {
	p = p.Normalize()
	CurrentPalette = p

	var (
		sentHex     string
		recvHex     string
		sentQuote   string
		recvQuote   string
		dateChipBG  string
		dateChipFG  string
		accentFg    string
		appTitleBg  lipgloss.Color
		appTitleFg  lipgloss.Color
		tabActiveBg lipgloss.Color
		tabActiveFg lipgloss.Color
		badgeFg     lipgloss.Color
		tickReadFg  string
	)

	switch p.Source {
	case "whatsapp-dark":
		ColorWhatsAppGreen = lipgloss.Color("#25D366")
		ColorTeal = lipgloss.Color("#128C7E")
		ColorDarkTeal = lipgloss.Color("#075E54")
		sentHex = "#005C4B"
		recvHex = "#202C33"
		sentQuote = "#025144"
		recvQuote = "#182229"
		ColorTextPrimary = lipgloss.Color("#E9EDEF")
		ColorTextMuted = lipgloss.Color("#8696A0")
		ColorBorder = lipgloss.Color("#374248")
		ColorBorderFocus = lipgloss.Color("#25D366")
		ColorHighlight = lipgloss.Color("#2A3942")
		ColorOnline = lipgloss.Color("#10B981")
		ColorOffline = lipgloss.Color("#EF4444")
		ColorConnecting = lipgloss.Color("#F59E0B")
		ColorBadge = lipgloss.Color("#25D366")

		dateChipBG = "#182229"
		dateChipFG = "#8696A0"
		appTitleBg = ColorTeal
		appTitleFg = lipgloss.Color("#FFFFFF")
		tabActiveBg = ColorDarkTeal
		tabActiveFg = lipgloss.Color("#FFFFFF")
		badgeFg = lipgloss.Color("#000000")
		tickReadFg = "#53BDEB"

	case "whatsapp-light":
		ColorWhatsAppGreen = lipgloss.Color(p.Accent)
		ColorTeal = lipgloss.Color("#008069")
		ColorDarkTeal = lipgloss.Color("#017561")
		sentHex = "#D9FDD3"
		recvHex = "#FFFFFF"
		sentQuote = "#C4F0BE"
		recvQuote = "#F0F2F5"
		ColorTextPrimary = lipgloss.Color("#111B21")
		ColorTextMuted = lipgloss.Color("#667781")
		ColorBorder = lipgloss.Color("#D1D7DB")
		ColorBorderFocus = lipgloss.Color("#008069")
		ColorHighlight = lipgloss.Color("#E9EDEF")
		ColorOnline = lipgloss.Color(p.Green)
		ColorOffline = lipgloss.Color(p.Red)
		ColorConnecting = lipgloss.Color(p.Yellow)
		ColorBadge = lipgloss.Color(p.Accent)

		dateChipBG = "#FFFFFF"
		dateChipFG = "#667781"
		accentFg = BestContrastForeground(p.Accent, "#111B21", "#FFFFFF")
		appTitleBg = ColorTeal
		appTitleFg = lipgloss.Color(accentFg)
		tabActiveBg = ColorDarkTeal
		tabActiveFg = lipgloss.Color(accentFg)
		badgeFg = lipgloss.Color(accentFg)
		tickReadFg = EnsureMinContrast(p.BrightCyan, sentHex, p.FG, 3.0)

	default:
		ColorWhatsAppGreen = lipgloss.Color(p.Accent)
		ColorTeal = lipgloss.Color(p.Accent)
		ColorDarkTeal = lipgloss.Color(p.Accent)
		ColorTextPrimary = lipgloss.Color(p.FG)
		ColorTextMuted = lipgloss.Color(p.Muted)
		ColorBorder = lipgloss.Color(BlendHex(p.BG, p.Muted, 0.55))
		ColorBorderFocus = lipgloss.Color(p.Accent)
		ColorHighlight = lipgloss.Color(BlendHex(p.LighterBG, p.Accent, 0.14))

		recvHex = p.LighterBG
		if p.IsLight {
			sentHex = BlendHex(p.BG, p.Accent, 0.20)
			sentQuote = BlendHex(sentHex, p.Accent, 0.18)
			recvQuote = BlendHex(recvHex, p.Muted, 0.16)
			dateChipBG = p.LighterBG
		} else {
			sentHex = BlendHex(p.BG, p.Accent, 0.28)
			sentQuote = BlendHex(sentHex, p.DarkBG, 0.38)
			recvQuote = BlendHex(recvHex, p.DarkBG, 0.42)
			dateChipBG = p.DarkBG
		}
		dateChipFG = p.Muted

		ColorOnline = lipgloss.Color(p.Green)
		ColorOffline = lipgloss.Color(p.Red)
		ColorConnecting = lipgloss.Color(p.Yellow)
		ColorBadge = lipgloss.Color(p.Accent)

		accentFg = BestContrastForeground(p.Accent, p.DarkBG, "#FFFFFF")
		appTitleBg = lipgloss.Color(p.Accent)
		appTitleFg = lipgloss.Color(accentFg)
		tabActiveBg = lipgloss.Color(p.Accent)
		tabActiveFg = lipgloss.Color(accentFg)
		badgeFg = lipgloss.Color(accentFg)
		tickReadFg = EnsureMinContrast(p.BrightCyan, sentHex, p.FG, 3.0)
	}

	ColorSentBubble = lipgloss.Color(sentHex)
	ColorRecvBubble = lipgloss.Color(recvHex)
	ColorSentQuoteBg = lipgloss.Color(sentQuote)
	ColorRecvQuoteBg = lipgloss.Color(recvQuote)

	GroupSenderColors = []lipgloss.Color{
		lipgloss.Color(p.Accent),
		lipgloss.Color(p.Green),
		lipgloss.Color(p.Blue),
		lipgloss.Color(p.Orange),
		lipgloss.Color(p.Magenta),
		lipgloss.Color(p.Cyan),
		lipgloss.Color(p.Yellow),
		lipgloss.Color(p.Red),
	}

	// Estilos Globais
	AppTitleStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(appTitleFg).
		Background(appTitleBg).
		Padding(0, 1)

	StatusOnlineStyle = lipgloss.NewStyle().
		Foreground(ColorOnline).
		Bold(true)

	StatusOfflineStyle = lipgloss.NewStyle().
		Foreground(ColorOffline).
		Bold(true)

	StatusConnectingStyle = lipgloss.NewStyle().
		Foreground(ColorConnecting).
		Bold(true)

	HeaderStyle = lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, false, true, false).
		BorderForeground(ColorBorder).
		Padding(0, 1)

	FooterStyle = lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), true, false, false, false).
		BorderForeground(ColorBorder).
		Foreground(ColorTextMuted).
		Padding(0, 1)

	ShortcutKeyStyle = lipgloss.NewStyle().
		Foreground(ColorWhatsAppGreen).
		Bold(true)

	// Estilos do Painel de Conversas (Barra Lateral Esquerda)
	ChatListPanelStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder)

	ChatListPanelFocusStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorderFocus)

	ChatListHeaderStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(ColorWhatsAppGreen).
		Padding(0, 1)

	ChatItemStyle = lipgloss.NewStyle().
		Padding(0, 1)

	ChatItemSelectedStyle = lipgloss.NewStyle().
		Background(ColorHighlight).
		Bold(true).
		Padding(0, 1)

	ChatNameStyle = lipgloss.NewStyle().
		Foreground(ColorTextPrimary).
		Bold(true)

	ChatTimeStyle = lipgloss.NewStyle().
		Foreground(ColorTextMuted)

	ChatPreviewStyle = lipgloss.NewStyle().
		Foreground(ColorTextMuted)

	BadgeStyle = lipgloss.NewStyle().
		Background(ColorBadge).
		Foreground(badgeFg).
		Bold(true).
		Padding(0, 1)

	// Estilos do Painel de Mensagens (Painel Direito)
	ChatViewPanelStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder)

	ChatViewPanelFocusStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorderFocus)

	ChatViewHeaderStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(ColorTextPrimary).
		Border(lipgloss.NormalBorder(), false, false, true, false).
		BorderForeground(ColorBorder).
		Padding(0, 1)

	// Estilos de Abas da Barra Lateral (Contatos vs Grupos)
	TabActiveStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(tabActiveFg).
		Background(tabActiveBg).
		Padding(0, 1)

	TabInactiveStyle = lipgloss.NewStyle().
		Foreground(ColorTextMuted).
		Padding(0, 1)

	TabDividerStyle = lipgloss.NewStyle().
		Foreground(ColorBorder)

	// Estilos da Barra de Busca (Barra Lateral)
	SearchBarActiveStyle = lipgloss.NewStyle().
		Foreground(ColorTextPrimary).
		Background(ColorHighlight).
		Padding(0, 1)

	SearchBarInactiveStyle = lipgloss.NewStyle().
		Foreground(ColorTextMuted).
		Padding(0, 1)

	SearchCountStyle = lipgloss.NewStyle().
		Foreground(ColorWhatsAppGreen).
		Bold(true)

	// Balões de Mensagens e Separação por Contato
	ContactHeaderStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(ColorWhatsAppGreen)

	YouHeaderStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(ColorTeal)

	DateDividerStyle = lipgloss.NewStyle().
		Foreground(ColorTextMuted).
		Bold(true).
		Align(lipgloss.Center)

	DateChipStyle = lipgloss.NewStyle().
		Background(lipgloss.Color(dateChipBG)).
		Foreground(lipgloss.Color(dateChipFG)).
		Padding(0, 2).
		Bold(true)

	SentMessageBubble = lipgloss.NewStyle().
		Background(ColorSentBubble).
		Foreground(ColorTextPrimary).
		Padding(0, 1)

	RecvMessageBubble = lipgloss.NewStyle().
		Background(ColorRecvBubble).
		Foreground(ColorTextPrimary).
		Padding(0, 1)

	MessageMetaStyle = lipgloss.NewStyle().
		Foreground(ColorTextMuted)

	MediaMetaStyle = lipgloss.NewStyle().
		Foreground(ColorTextMuted)

	TickSentStyle = lipgloss.NewStyle().
		Foreground(ColorTextMuted)

	TickDeliveredStyle = lipgloss.NewStyle().
		Foreground(ColorTextMuted)

	TickReadStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color(tickReadFg))

	TickPendingStyle = lipgloss.NewStyle().
		Foreground(ColorTextMuted)

	// Estilos de Citação, Seleção e Banner de Resposta
	QuoteBarStyle = lipgloss.NewStyle().
		Foreground(ColorWhatsAppGreen).
		Bold(true)

	QuoteAuthorStyle = lipgloss.NewStyle().
		Foreground(ColorWhatsAppGreen).
		Bold(true)

	QuoteTextStyle = lipgloss.NewStyle().
		Foreground(ColorTextMuted)

	SelectedBubbleMarkerStyle = lipgloss.NewStyle().
		Foreground(ColorWhatsAppGreen).
		Bold(true)

	ReplyBannerStyle = lipgloss.NewStyle().
		Background(ColorHighlight).
		Foreground(ColorTextPrimary).
		Padding(0, 1)

	// Input de Texto
	InputContainerStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Padding(0, 1)

	InputContainerFocusStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorderFocus).
		Padding(0, 1)

	// QR Code Screen Styles
	QRBoxStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorWhatsAppGreen).
		Padding(1, 2).
		Align(lipgloss.Center)

	QRTitleStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(ColorWhatsAppGreen).
		MarginBottom(1)

	QRInstructionStyle = lipgloss.NewStyle().
		Foreground(ColorTextPrimary).
		MarginBottom(1)
}
