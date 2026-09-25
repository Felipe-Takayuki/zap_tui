package views

// LayoutDimensions guarda as dimensões calculadas de cada painel
type LayoutDimensions struct {
	HeaderHeight int
	FooterHeight int
	BodyHeight   int
	LeftWidth    int
	RightWidth   int
	VpWidth      int
	VpHeight     int
}

// ComputeLayout calcula rigorosamente as larguras e alturas da interface para
// garantir que a altura total nunca ultrapasse a altura do terminal (evitando rolagem de tela).
// Ele deixa uma margem de segurança de 1 linha na altura e 1 coluna na largura para evitar que
// terminais com DECAWM (DEC Autowrap Mode) acionem rolagem implícita no canto inferior direito.
func ComputeLayout(width, height int) LayoutDimensions {
	headerHeight := 2
	footerHeight := 2
	// Margem de segurança de 1 linha na altura para que a linha mais baixa nunca toque
	// a última linha física do terminal (prevenindo scroll acidental ao desenhar).
	bodyHeight := height - headerHeight - footerHeight - 1
	if bodyHeight < 6 {
		bodyHeight = 6
	}

	// Largura utilizável com margem de segurança de 1 coluna
	usableWidth := width - 1
	if usableWidth < 30 {
		usableWidth = width
	}

	leftWidth := usableWidth * 30 / 100
	if leftWidth < 32 {
		leftWidth = 32
	}
	if leftWidth > 46 {
		leftWidth = 46
	}
	rightWidth := usableWidth - leftWidth
	if rightWidth < 10 {
		rightWidth = 10
	}

	// Painel direito:
	// - 2 linhas: borda arredondada superior e inferior (rightPanelStyle)
	// - 2 linhas: cabeçalho da conversa (rightHeader com borda inferior)
	// - 3 linhas: caixa de input (inputBox com borda arredondada)
	// Espaço vertical fixo consumido = 2 + 2 + 3 = 7 linhas
	vpHeight := bodyHeight - 7
	if vpHeight < 2 {
		vpHeight = 2
	}
	vpWidth := rightWidth - 4
	if vpWidth < 10 {
		vpWidth = 10
	}

	return LayoutDimensions{
		HeaderHeight: headerHeight,
		FooterHeight: footerHeight,
		BodyHeight:   bodyHeight,
		LeftWidth:    leftWidth,
		RightWidth:   rightWidth,
		VpWidth:      vpWidth,
		VpHeight:     vpHeight,
	}
}
