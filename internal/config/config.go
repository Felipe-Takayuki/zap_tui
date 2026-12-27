package config

import (
	"flag"
	"os"
	"path/filepath"
)

// Config armazena os parâmetros de inicialização do aplicativo
type Config struct {
	DBPath      string
	MediaDir    string
	LogFilePath string
	Theme       string
	Debug       bool
}

// LoadConfig carrega as configurações via flags de linha de comando ou padrões
func LoadConfig() *Config {
	homeDir, err := os.UserHomeDir()
	defaultDB := "zap_session.db"
	defaultMediaDir := "zap_media"
	if err == nil {
		appDir := filepath.Join(homeDir, ".zap_tui")
		_ = os.MkdirAll(appDir, 0750)
		defaultDB = filepath.Join(appDir, "session.db")
		defaultMediaDir = filepath.Join(appDir, "media")
	}

	dbPath := flag.String("db", defaultDB, "Caminho do arquivo de banco de dados SQLite para sessão e mensagens")
	mediaDir := flag.String("media-dir", defaultMediaDir, "Diretório para cache local de mídias (imagens, figurinhas e vídeos)")
	logFile := flag.String("log", "", "Caminho do arquivo de log (deixe vazio para desativar logs de rede)")
	theme := flag.String("theme", "system", "Tema da interface (system, whatsapp, whatsapp-light ou nome de tema Omarchy)")
	debug := flag.Bool("debug", false, "Habilitar modo de depuração")

	flag.Parse()

	return &Config{
		DBPath:      *dbPath,
		MediaDir:    *mediaDir,
		LogFilePath: *logFile,
		Theme:       *theme,
		Debug:       *debug,
	}
}
