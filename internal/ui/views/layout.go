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
func ComputeLayout(width, height int) LayoutDimensions {
	headerHeight := 2
	footerHeight := 2
	bodyHeight := height - headerHeight - footerHeight
	if bodyHeight < 6 {
		bodyHeight = 6
	}

	leftWidth := width * 30 / 100
	if leftWidth < 32 {
		leftWidth = 32
	}
	if leftWidth > 46 {
		leftWidth = 46
	}
	rightWidth := width - leftWidth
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
