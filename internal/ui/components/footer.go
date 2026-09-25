package components

import (
	"zap_tui/internal/ui/styles"
)

// RenderFooter renderiza o rodapé com os atalhos de navegação
func RenderFooter(width int) string {
	renderKey := func(key, desc string) string {
		return styles.ShortcutKeyStyle.Render(key) + " " + desc
	}

	shortcuts := renderKey("[Tab]", "Foco") + "  •  " +
		renderKey("[1-4/←/→]", "Abas") + "  •  " +
		renderKey("[↑/↓]", "Navegar") + "  •  " +
		renderKey("[Enter]", "Abrir/Enviar") + "  •  " +
		renderKey("[Esc]", "Lista") + "  •  " +
		renderKey("[Ctrl+C]", "Sair")

	return styles.FooterStyle.Width(width - 2).Render(shortcuts)
}
