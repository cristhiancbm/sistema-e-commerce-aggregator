package config

import (
	"os"
	"strings"
)

// Config contiene la configuración de conexión a la base de datos MySQL,
// el contenedor de navegador para Lightpanda y el servidor HTTP.
type Config struct {
	Host        string
	Port        string
	User        string
	Password    string
	Name        string
	BrowserPort string
	ServerPort  string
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
