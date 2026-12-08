package main

import (
	"bufio"
	"os"
	"strings"
)

// chargerEnv lit un fichier .env (lignes CLE=valeur) et place chaque valeur
// dans les variables d'environnement du programme.
// - Les lignes vides et les commentaires (#) sont ignorés.
// - Une variable déjà définie dans le terminal n'est jamais écrasée.
// - Si le fichier n'existe pas, ce n'est pas une erreur : on continue.
// Ainsi, la clé RESTCOUNTRIES_KEY n'est jamais écrite dans le code (S8).
func chargerEnv(chemin string) error {
	fichier, err := os.Open(chemin)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer fichier.Close()

	lecteur := bufio.NewScanner(fichier)
	for lecteur.Scan() {
		ligne := strings.TrimSpace(lecteur.Text())
		if ligne == "" || strings.HasPrefix(ligne, "#") {
			continue
		}
		cle, valeur, trouve := strings.Cut(ligne, "=")
		if !trouve {
			continue
		}
		cle = strings.TrimSpace(cle)
		valeur = strings.Trim(strings.TrimSpace(valeur), `"'`)
		if _, dejaDefinie := os.LookupEnv(cle); !dejaDefinie {
			os.Setenv(cle, valeur)
		}
	}
	return lecteur.Err()
}

// lireEnv renvoie la valeur d'une variable d'environnement,
// ou la valeur par défaut si elle est vide.
func lireEnv(cle, parDefaut string) string {
	if v := strings.TrimSpace(os.Getenv(cle)); v != "" {
		return v
	}
	return parDefaut
}
