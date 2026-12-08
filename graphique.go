package main

// graphique.go : le serveur calcule le nombre de pays par région et
// dessine lui-même un graphique en barres au format SVG (S7).
// Aucun JavaScript, aucune bibliothèque : juste du texte SVG écrit en Go.

import (
	"fmt"
	"html"
	"sort"
	"strings"
)

// Barre : une ligne du graphique.
type Barre struct {
	Region string
	Nombre int
}

// CompterParRegion compte les pays de chaque région, du plus grand au plus petit.
func CompterParRegion(tous []Pays) []Barre {
	compte := map[string]int{}
	for _, p := range tous {
		if p.Region != "" {
			compte[p.Region]++
		}
	}
	barres := make([]Barre, 0, len(compte))
	for r, n := range compte {
		barres = append(barres, Barre{Region: r, Nombre: n})
	}
	sort.Slice(barres, func(i, j int) bool {
		if barres[i].Nombre != barres[j].Nombre {
			return barres[i].Nombre > barres[j].Nombre
		}
		return barres[i].Region < barres[j].Region
	})
	return barres
}

// GraphiqueSVG renvoie le dessin complet (barres horizontales).
func GraphiqueSVG(barres []Barre) []byte {
	const (
		largeur      = 680
		margeGauche  = 130
		margeDroite  = 60
		hauteurBarre = 30
		espace       = 16
		haut         = 20
	)
	hauteur := haut*2 + len(barres)*(hauteurBarre+espace)
	if len(barres) == 0 {
		hauteur = 80
	}
	maximum := 1
	for _, b := range barres {
		if b.Nombre > maximum {
			maximum = b.Nombre
		}
	}
	zone := float64(largeur - margeGauche - margeDroite)

	var s strings.Builder
	fmt.Fprintf(&s, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" aria-labelledby="titre desc" font-family="Inter, Segoe UI, Arial, sans-serif">`, largeur, hauteur)
	s.WriteString(`<title id="titre">Nombre de pays par région</title>`)
	s.WriteString(`<desc id="desc">Graphique en barres calculé par le serveur Go à partir des données REST Countries.</desc>`)
	s.WriteString(`<defs><linearGradient id="degrade" x1="0" x2="1"><stop offset="0" stop-color="#5a1530"/><stop offset="1" stop-color="#c9a227"/></linearGradient></defs>`)

	if len(barres) == 0 {
		s.WriteString(`<text x="20" y="45" font-size="15" fill="#6b7280">Aucune donnée à afficher.</text>`)
	}
	for i, b := range barres {
		y := haut + i*(hauteurBarre+espace)
		l := zone * float64(b.Nombre) / float64(maximum)
		if l < 4 {
			l = 4
		}
		nom := html.EscapeString(RegionFR(b.Region)) // on échappe toujours un texte venant de l'API
		fmt.Fprintf(&s, `<text x="%d" y="%d" text-anchor="end" font-size="15" fill="#1f2937">%s</text>`, margeGauche-14, y+20, nom)
		fmt.Fprintf(&s, `<rect x="%d" y="%d" width="%.0f" height="%d" fill="#f4ebe8" rx="8"/>`, margeGauche, y, zone, hauteurBarre)
		fmt.Fprintf(&s, `<rect x="%d" y="%d" width="%.1f" height="%d" fill="url(#degrade)" rx="8"><title>%s : %d pays</title></rect>`, margeGauche, y, l, hauteurBarre, nom, b.Nombre)
		fmt.Fprintf(&s, `<text x="%.1f" y="%d" font-size="14" font-weight="600" fill="#5a1530">%d</text>`, float64(margeGauche)+l+10, y+20, b.Nombre)
	}
	s.WriteString(`</svg>`)
	return []byte(s.String())
}
