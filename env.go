package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

// chargerEnv lit un fichier clé=valeur (comme .env) et alimente les variables d'environnement.
// Si le fichier n'existe pas, il ne retourne pas d'erreur bloquante.
func chargerEnv(chemin string) error {
	f, err := os.Open(chemin)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		ligne := strings.TrimSpace(scanner.Text())
		if ligne == "" || strings.HasPrefix(ligne, "#") {
			continue
		}

		cle, valeur, ok := strings.Cut(ligne, "=")
		if !ok {
			continue
		}

		cle = strings.TrimSpace(cle)
		valeur = strings.TrimSpace(valeur)
		valeur = strings.Trim(valeur, `"'`)

		if cle != "" {
			_ = os.Setenv(cle, valeur)
		}
	}

	return scanner.Err()
}

// getEnvOrDefault retourne la valeur d'une variable d'environnement ou une valeur par défaut.
func getEnvOrDefault(cle, defaut string) string {
	val := strings.TrimSpace(os.Getenv(cle))
	if val == "" {
		return defaut
	}
	return val
}

// chargerConfig construit la configuration complète de l'application.
func chargerConfig() Config {
	_ = chargerEnv(".env")

	port := getEnvOrDefault("PORT", "8080")
	baseURL := strings.TrimRight(getEnvOrDefault("API_BASE_URL", "https://restcountries.com/v3.1"), "/")
	secoursPath := getEnvOrDefault("SECOURS_PATH", "data/secours.json")

	timeoutSec := 8
	if rawTimeout := getEnvOrDefault("API_TIMEOUT_SEC", "8"); rawTimeout != "" {
		if parsed, err := strconv.Atoi(rawTimeout); err == nil && parsed > 0 {
			timeoutSec = parsed
		}
	}

	return Config{
		Port:        port,
		APIBaseURL:  baseURL,
		Timeout:     time.Duration(timeoutSec) * time.Second,
		SecoursPath: secoursPath,
	}
}
