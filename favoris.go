package main

// favoris.go (Niveau +) : la mémoire des favoris, enregistrée côté serveur
// dans data/favoris.json (une simple liste de codes à 3 lettres).

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// Favoris est partagé par toutes les requêtes : le mutex empêche deux
// visiteurs d'écrire le fichier en même temps.
type Favoris struct {
	mu     sync.Mutex
	chemin string
	codes  []string
}

// ChargerFavoris lit le fichier ; s'il n'existe pas, on démarre avec une liste vide.
func ChargerFavoris(chemin string) (*Favoris, error) {
	f := &Favoris{chemin: chemin}
	contenu, err := os.ReadFile(chemin)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return nil, err
	}
	if len(contenu) > 0 {
		if err := json.Unmarshal(contenu, &f.codes); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// Liste renvoie une copie des codes favoris.
func (f *Favoris) Liste() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.codes...)
}

// Contient indique si un code est déjà en favori.
func (f *Favoris) Contient(code string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.indice(code) >= 0
}

// Ajouter ajoute un code (sans doublon) puis enregistre le fichier.
func (f *Favoris) Ajouter(code string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.indice(code) >= 0 {
		return nil
	}
	f.codes = append(f.codes, code)
	sort.Strings(f.codes)
	return f.sauver()
}

// Retirer enlève un code puis enregistre le fichier.
func (f *Favoris) Retirer(code string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.indice(code)
	if i < 0 {
		return nil
	}
	f.codes = append(f.codes[:i], f.codes[i+1:]...)
	return f.sauver()
}

func (f *Favoris) indice(code string) int {
	for i, c := range f.codes {
		if c == code {
			return i
		}
	}
	return -1
}

// sauver écrit d'abord un fichier temporaire puis le renomme :
// si le programme s'arrête en plein milieu, l'ancien fichier reste intact.
func (f *Favoris) sauver() error {
	if f.codes == nil {
		f.codes = []string{}
	}
	contenu, err := json.MarshalIndent(f.codes, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.chemin), 0o755); err != nil {
		return err
	}
	temporaire := f.chemin + ".tmp"
	if err := os.WriteFile(temporaire, contenu, 0o644); err != nil {
		return err
	}
	return os.Rename(temporaire, f.chemin)
}
