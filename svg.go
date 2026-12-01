package main

import (
	"fmt"
	"html"
	"strings"
)

// PointBarre représente une ligne/barre du graphique SVG.
type PointBarre struct {
	Label  string
	Valeur float64
}

// GenererGraphiqueBarresSVG génère un diagramme en barres horizontales au format SVG.
func GenererGraphiqueBarresSVG(points []PointBarre, largeur, hauteur int) string {
	if largeur <= 0 {
		largeur = 600
	}
	if hauteur <= 0 {
		hauteur = 300
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" role="img">`, largeur, hauteur, largeur, hauteur)
	fmt.Fprintf(&b, `<rect x="0" y="0" width="%d" height="%d" fill="#ffffff" />`, largeur, hauteur)

	if len(points) == 0 {
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-family="sans-serif" font-size="14" fill="#555555">Aucune donnée à afficher</text>`, 20, hauteur/2)
		b.WriteString(`</svg>`)
		return b.String()
	}

	maxVal := 0.0
	for _, p := range points {
		if p.Valeur > maxVal {
			maxVal = p.Valeur
		}
	}
	if maxVal <= 0 {
		maxVal = 1
	}

	margeGauche := 120
	margeDroite := 30
	margeHaut := 25
	margeBas := 25

	zoneUtileLargeur := largeur - margeGauche - margeDroite
	if zoneUtileLargeur < 50 {
		zoneUtileLargeur = 50
	}

	zoneUtileHauteur := hauteur - margeHaut - margeBas
	pasLigne := float64(zoneUtileHauteur) / float64(len(points))
	hauteurBarre := pasLigne * 0.6
	if hauteurBarre > 36 {
		hauteurBarre = 36
	}
	if hauteurBarre < 8 {
		hauteurBarre = 8
	}

	for i, p := range points {
		yCentre := float64(margeHaut) + (float64(i)+0.5)*pasLigne
		yBarre := yCentre - hauteurBarre/2
		largeurBarre := (p.Valeur / maxVal) * float64(zoneUtileLargeur)
		if largeurBarre < 0 {
			largeurBarre = 0
		}

		labelEchappe := html.EscapeString(p.Label)
		fmt.Fprintf(&b, `<text x="12" y="%.1f" font-family="sans-serif" font-size="13" fill="#111111" dominant-baseline="middle">%s</text>`, yCentre, labelEchappe)
		fmt.Fprintf(&b, `<rect x="%d" y="%.1f" width="%.1f" height="%.1f" rx="4" fill="#2563eb" />`, margeGauche, yBarre, largeurBarre, hauteurBarre)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-family="sans-serif" font-size="12" fill="#333333" dominant-baseline="middle">%.0f</text>`, float64(margeGauche)+largeurBarre+8, yCentre, p.Valeur)
	}

	b.WriteString(`</svg>`)
	return b.String()
}