package config

import (
	"os"
	"strings"
)

// Config contiene la configuración de conexión a la base de datos MySQL,
// el contenedor de navegador para Lightpanda, el servidor HTTP y el LLM.
type Config struct {
	Host        string
	Port        string
	User        string
	Password    string
	Name        string
	BrowserPort string
	ServerPort  string

	// Configuración opcional del LLM (compatible con OpenAI Chat Completions).
	LLMBaseURL string
	LLMAPIKey  string
	LLMModel   string
	MCPBinPath string

	// Configuración SMTP (Brevo) para notificaciones transaccionales.
	BrevoSMTPHost     string
	BrevoSMTPPort     string
	BrevoSMTPUser     string
	BrevoSMTPPassword string
	BrevoSenderEmail  string
	BrevoSenderName   string

	// Moneda para presentación (notificaciones/UI).
	CurrencySymbol string
}

// Load lee las variables de entorno desde el archivo .env
// y retorna la configuración de base de datos.
func Load() Config {
	loadEnvFile(".env")

	return Config{
		Host:        getEnv("HOST_DB", "127.0.0.1"),
		Port:        getEnv("PORT_DB", "3306"),
		User:        getEnv("USER_DB", "root"),
		Password:    getEnv("PASSWORD_DB", ""),
		Name:        getEnv("NAME_DB", "ecommerce_db"),
		BrowserPort: getEnv("PORT_LIGHTPANDA", "9222"),
		ServerPort:  getEnv("SERVER_PORT", "8080"),

		LLMBaseURL: getEnv("LLM_BASE_URL", "https://api.groq.com/openai/v1"),
		LLMAPIKey:  getEnv("LLM_API_KEY", ""),
		LLMModel:   getEnv("LLM_MODEL", "llama-3.3-70b-versatile"),
		MCPBinPath: getEnv("MCP_BIN_PATH", ""),

		BrevoSMTPHost:     getEnv("BREVO_SMTP_HOST", "smtp-relay.brevo.com"),
		BrevoSMTPPort:     getEnv("BREVO_SMTP_PORT", "587"),
		BrevoSMTPUser:     getEnv("BREVO_SMTP_USER", ""),
		BrevoSMTPPassword: getEnv("BREVO_SMTP_PASSWORD", ""),
		BrevoSenderEmail:  getEnv("BREVO_SENDER_EMAIL", ""),
		BrevoSenderName:   getEnv("BREVO_SENDER_NAME", "E-Commerce Aggregator"),

		CurrencySymbol: getEnv("CURRENCY_SYMBOL", "$"),
	}
}

// loadEnvFile parsea un archivo .env simple (KEY=VALUE) y lo aplica al entorno.
// Solo asigna variables que aún no estén definidas en el entorno real.
func loadEnvFile(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return // si no existe el .env, se usan los defaults
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		keyValue := strings.SplitN(line, "=", 2)
		if len(keyValue) != 2 {
			continue
		}
		key := strings.TrimSpace(keyValue[0])
		value := strings.Trim(strings.TrimSpace(keyValue[1]), `"'`)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, value)
		}
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}
