package main

import (
	"sort"
	"strings"
)

// Element représente une entrée générique du catalogue en attendant models.go.
type Element struct {
	ID        string
	Nom       string
	Categorie string
	Valeur    float64
}

// FiltrerParCategorie garde les éléments qui correspondent à la catégorie demandée.
func FiltrerParCategorie(items []Element, categorie string) []Element {
	cible := strings.TrimSpace(strings.ToLower(categorie))
	if cible == "" {
		return items
	}

	resultat := make([]Element, 0)
	for _, item := range items {
		if strings.ToLower(strings.TrimSpace(item.Categorie)) == cible {
			resultat = append(resultat, item)
		}
	}
	return resultat
}

// RechercherParNom garde les éléments dont le nom contient motCle.
func RechercherParNom(items []Element, motCle string) []Element {
	requete := strings.TrimSpace(strings.ToLower(motCle))
	if requete == "" {
		return items
	}

	resultat := make([]Element, 0)
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Nom), requete) {
			resultat = append(resultat, item)
		}
	}
	return resultat
}

// TrierParValeur renvoie une nouvelle tranche triée selon Valeur.
func TrierParValeur(items []Element, croissant bool) []Element {
	copie := make([]Element, len(items))
	copy(copie, items)

	sort.Slice(copie, func(i, j int) bool {
		if croissant {
			return copie[i].Valeur < copie[j].Valeur
		}
		return copie[i].Valeur > copie[j].Valeur
	})

	return copie
}