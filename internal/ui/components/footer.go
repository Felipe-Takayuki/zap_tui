package components

import (
	"zap_tui/internal/ui/styles"
)

// RenderFooter renderiza o rodapé com os atalhos de navegação
func RenderFooter(width int) string {
	renderKey := func(key, desc string) string {
		return styles.ShortcutKeyStyle.Render(key) + " " + desc
	}

	var shortcuts string
	if width >= 160 {
		shortcuts = renderKey("[Tab]", "Foco") + " • " +
			renderKey("[/|^F]", "Buscar") + " • " +
			renderKey("[1-4/←/→]", "Abas") + " • " +
			renderKey("[↑/↓]", "Navegar") + " • " +
			renderKey("[^O|/img]", "Anexar") + " • " +
			renderKey("[o|/ver]", "Mídia") + " • " +
			renderKey("[Enter]", "Abrir/Enviar") + " • " +
			renderKey("[Esc]", "Lista") + " • " +
			renderKey("[Ctrl+C]", "Sair")
	} else if width >= 135 {
		shortcuts = renderKey("[Tab]", "Foco") + " • " +
			renderKey("[/|^F]", "Buscar") + " • " +
			renderKey("[1-4/←/→]", "Abas") + " • " +
			renderKey("[↑/↓]", "Navegar") + " • " +
			renderKey("[^O|o]", "Mídia") + " • " +
			renderKey("[Enter]", "Abrir/Enviar") + " • " +
			renderKey("[Esc]", "Lista") + " • " +
			renderKey("[Ctrl+C]", "Sair")
	} else if width >= 115 {
		shortcuts = renderKey("[Tab]", "Foco") + "  •  " +
			renderKey("[/|^F]", "Buscar") + "  •  " +
			renderKey("[1-4/←/→]", "Abas") + "  •  " +
			renderKey("[↑/↓]", "Navegar") + "  •  " +
			renderKey("[Enter]", "Abrir/Enviar") + "  •  " +
			renderKey("[Esc]", "Lista") + "  •  " +
			renderKey("[Ctrl+C]", "Sair")
	} else if width >= 85 {
		shortcuts = renderKey("[Tab]", "Foco") + " • " +
			renderKey("[/|^F]", "Buscar") + " • " +
			renderKey("[1-4]", "Abas") + " • " +
			renderKey("[↑↓]", "Nav") + " • " +
			renderKey("[↵]", "Abrir") + " • " +
			renderKey("[Esc]", "Lista") + " • " +
			renderKey("[^C]", "Sair")
	} else if width >= 65 {
		shortcuts = renderKey("[Tab]", "Foco") + " • " +
			renderKey("[/]", "Busca") + " • " +
			renderKey("[1-4]", "Abas") + " • " +
			renderKey("[↵]", "Abrir") + " • " +
			renderKey("[^C]", "Sair")
	} else {
		shortcuts = renderKey("[Tab]", "Foco") + " • " +
			renderKey("[/]", "Busca") + " • " +
			renderKey("[↵]", "Abrir") + " • " +
			renderKey("[^C]", "Sair")
	}

	return styles.FooterStyle.Width(width - 2).Height(1).MaxHeight(2).Render(shortcuts)
}
