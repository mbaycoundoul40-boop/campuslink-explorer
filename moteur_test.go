package main

import (
	"strings"
	"testing"
)

// TestFiltrerParCategorie vérifie le filtrage par catégorie, la casse, les espaces et le filtre vide.
func TestFiltrerParCategorie(t *testing.T) {
	items := []Element{
		{ID: "1", Nom: "Salle 101", Categorie: "Salle", Valeur: 30},
		{ID: "2", Nom: "Amphi A", Categorie: "Amphi", Valeur: 150},
		{ID: "3", Nom: "Salle 202", Categorie: "Salle", Valeur: 25},
	}

	// Filtre avec majuscules et espaces autour
	salles := FiltrerParCategorie(items, "  SALLE ")
	if len(salles) != 2 {
		t.Fatalf("attendu 2 éléments pour 'SALLE', obtenu %d", len(salles))
	}

	// Filtre vide : doit renvoyer tous les éléments
	tous := FiltrerParCategorie(items, "")
	if len(tous) != 3 {
		t.Fatalf("attendu 3 éléments pour un filtre vide, obtenu %d", len(tous))
	}
}

// TestRechercherParNom vérifie la recherche partielle insensible à la casse.
func TestRechercherParNom(t *testing.T) {
	items := []Element{
		{ID: "1", Nom: "Bâtiment A - Salle 101", Categorie: "Salle", Valeur: 30},
		{ID: "2", Nom: "Amphithéâtre Lumière", Categorie: "Amphi", Valeur: 150},
		{ID: "3", Nom: "Bâtiment B - Salle 204", Categorie: "Salle", Valeur: 25},
	}

	// Recherche d'un morceau du nom en minuscules
	trouves := RechercherParNom(items, "salle 204")
	if len(trouves) != 1 || trouves[0].ID != "3" {
		t.Fatalf("attendu l'élément ID 3, obtenu %+v", trouves)
	}

	// Mot-clé absent : doit renvoyer une liste vide
	absents := RechercherParNom(items, "inexistant")
	if len(absents) != 0 {
		t.Fatalf("attendu 0 élément pour un mot-clé absent, obtenu %d", len(absents))
	}
}

// TestTrierParValeur vérifie le tri croissant, décroissant et la non-modification de la liste source.
func TestTrierParValeur(t *testing.T) {
	items := []Element{
		{ID: "1", Nom: "Moyen", Categorie: "Salle", Valeur: 50},
		{ID: "2", Nom: "Grand", Categorie: "Amphi", Valeur: 200},
		{ID: "3", Nom: "Petit", Categorie: "Salle", Valeur: 10},
	}

	croissant := TrierParValeur(items, true)
	if croissant[0].ID != "3" || croissant[1].ID != "1" || croissant[2].ID != "2" {
		t.Fatalf("ordre croissant incorrect : %+v", croissant)
	}

	decroissant := TrierParValeur(items, false)
	if decroissant[0].ID != "2" || decroissant[1].ID != "1" || decroissant[2].ID != "3" {
		t.Fatalf("ordre décroissant incorrect : %+v", decroissant)
	}

	// Vérifie que la liste d'origine n'a pas changé d'ordre
	if items[0].ID != "1" || items[1].ID != "2" || items[2].ID != "3" {
		t.Fatalf("la liste originale a été modifiée : %+v", items)
	}
}

// TestGenererGraphiqueBarresSVG vérifie le rendu SVG sur liste vide, dimensions par défaut et données valides.
func TestGenererGraphiqueBarresSVG(t *testing.T) {
	// Cas 1 : aucune donnée
	svgVide := GenererGraphiqueBarresSVG(nil, 500, 200)
	if !strings.Contains(svgVide, "<svg") || !strings.Contains(svgVide, "Aucune donnée à afficher") {
		t.Fatalf("le SVG vide ne contient pas le message attendu : %s", svgVide)
	}

	// Cas 2 : dimensions invalides (<= 0) : doit retomber sur 600x300
	svgDefaut := GenererGraphiqueBarresSVG(nil, 0, -10)
	if !strings.Contains(svgDefaut, `width="600" height="300"`) {
		t.Fatalf("les dimensions par défaut 600x300 n'ont pas été appliquées : %s", svgDefaut)
	}

	// Cas 3 : points valides + caractère spécial à échapper dans le label
	points := []PointBarre{
		{Label: "Nanterre", Valeur: 10},
		{Label: "A & B", Valeur: 20},
	}
	svg := GenererGraphiqueBarresSVG(points, 600, 240)

	if !strings.HasPrefix(svg, "<svg") || !strings.HasSuffix(svg, "</svg>") {
		t.Fatalf("balises <svg> manquantes : %s", svg)
	}
	if strings.Count(svg, "<rect ") != 3 {
		t.Fatalf("attendu 3 balises <rect> (1 fond + 2 barres), trouvé %d", strings.Count(svg, "<rect "))
	}
	if !strings.Contains(svg, "A &amp; B") {
		t.Fatalf("le caractère '&' aurait dû être échappé en '&amp;' dans : %s", svg)
	}
}