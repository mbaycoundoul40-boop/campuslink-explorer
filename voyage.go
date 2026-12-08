package main

// voyage.go : les « infos pratiques » d'un pays pour un voyageur
// (indicatif téléphonique, sens de conduite, monnaie, organisations…),
// calculées à partir des champs de REST Countries, et traduites en français.

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// InfosVoyage : les champs de l'API utiles à un touriste.
// Ils sont intégrés dans Pays (voir api.go) grâce à l'« embedding » Go.
type InfosVoyage struct {
	Indicatifs []string `json:"calling_codes"`
	Domaines   []string `json:"tlds"`
	Voitures   struct {
		Cote string `json:"driving_side"`
	} `json:"cars"`
	Unites struct {
		Systeme     string `json:"measurement_system"`
		Temperature string `json:"temperature_scale"`
	} `json:"units"`
	Adhesions  map[string]bool `json:"memberships"`
	Calendrier struct {
		DebutSemaine string `json:"start_of_week"`
	} `json:"date"`
	CoordPays struct {
		Lat float64 `json:"lat"`
		Lng float64 `json:"lng"`
	} `json:"coordinates"`

	// Calculés par preparerVoyage.
	CapLat, CapLng float64 `json:"-"`
	CapOK          bool    `json:"-"` // vrai si on connaît les coordonnées de la capitale
}

// preparerVoyage lit les coordonnées de la capitale et traduit les langues et monnaies.
func (p *Pays) preparerVoyage() {
	// Coordonnées de la capitale : [{"name":"Madrid","coordinates":{"lat":40.4,"lng":-3.7}}]
	var caps []struct {
		Coord *struct {
			Lat float64 `json:"lat"`
			Lng float64 `json:"lng"`
		} `json:"coordinates"`
	}
	if json.Unmarshal(p.CapitalesBrut, &caps) == nil && len(caps) > 0 && caps[0].Coord != nil {
		p.CapLat, p.CapLng, p.CapOK = caps[0].Coord.Lat, caps[0].Coord.Lng, true
	} else if p.CoordPays.Lat != 0 || p.CoordPays.Lng != 0 {
		p.CapLat, p.CapLng, p.CapOK = p.CoordPays.Lat, p.CoordPays.Lng, true
	}

	// Monnaies avec symbole : [{"code":"EUR","name":"Euro","symbol":"€"}]
	var monnaies []struct {
		Code    string `json:"code"`
		Nom     string `json:"name"`
		Symbole string `json:"symbol"`
	}
	if json.Unmarshal(p.MonnaiesBrut, &monnaies) == nil && len(monnaies) > 0 {
		p.Monnaies = nil
		for _, m := range monnaies {
			texte := m.Nom
			if m.Symbole != "" && m.Code != "" {
				texte += fmt.Sprintf(" (%s, %s)", m.Symbole, m.Code)
			} else if m.Code != "" {
				texte += " (" + m.Code + ")"
			}
			p.Monnaies = append(p.Monnaies, texte)
		}
	}

	// Langues en français quand on connaît la traduction.
	for i, l := range p.Langues {
		if fr, ok := languesFR[strings.ToLower(l)]; ok {
			p.Langues[i] = fr
		}
	}
}

// IndicatifTexte : "+34" ou "+1, +1-684".
func (p Pays) IndicatifTexte() string {
	var t []string
	for _, i := range p.Indicatifs {
		if i != "" && !strings.HasPrefix(i, "+") {
			i = "+" + i
		}
		t = append(t, i)
	}
	return strings.Join(t, ", ")
}

// Conduite : "à droite" ou "à gauche".
func (p Pays) Conduite() string {
	switch strings.ToLower(p.Voitures.Cote) {
	case "right":
		return "À droite"
	case "left":
		return "À gauche"
	}
	return ""
}

// SystemeMesure : "Métrique (km, kg)" ou "Impérial (miles, livres)".
func (p Pays) SystemeMesure() string {
	switch strings.ToLower(p.Unites.Systeme) {
	case "metric":
		return "Métrique (km, kg)"
	case "imperial":
		return "Impérial (miles, livres)"
	case "us", "us customary":
		return "Américain (miles, livres)"
	}
	return p.Unites.Systeme
}

// DebutSemaine : "Lundi", "Dimanche"…
func (p Pays) DebutSemaine() string {
	jours := map[string]string{"monday": "Lundi", "sunday": "Dimanche", "saturday": "Samedi", "friday": "Vendredi"}
	if j, ok := jours[strings.ToLower(p.Calendrier.DebutSemaine)]; ok {
		return j
	}
	return p.Calendrier.DebutSemaine
}

// Organisations : les groupes dont le pays fait partie, en français.
func (p Pays) Organisations() []string {
	noms := map[string]string{
		"un": "ONU", "eu": "Union européenne", "eurozone": "Zone euro", "schengen": "Espace Schengen",
		"african_union": "Union africaine", "arab_league": "Ligue arabe", "asean": "ASEAN",
		"brics": "BRICS", "commonwealth": "Commonwealth", "g20": "G20", "g7": "G7", "nato": "OTAN",
		"oecd": "OCDE", "opec": "OPEP",
	}
	var liste []string
	for cle, membre := range p.Adhesions {
		if nom, ok := noms[cle]; ok && membre {
			liste = append(liste, nom)
		}
	}
	sort.Strings(liste)
	return liste
}

// ConseilSchengen : petite phrase utile pour un voyageur européen.
func (p Pays) ConseilSchengen() string {
	if p.Adhesions["schengen"] {
		return "Espace Schengen : pas de contrôle aux frontières intérieures pour les voyageurs de l'espace Schengen."
	}
	return ""
}

// languesFR : traduction des langues les plus courantes.
var languesFR = map[string]string{
	"english": "Anglais", "french": "Français", "spanish": "Espagnol", "portuguese": "Portugais",
	"german": "Allemand", "italian": "Italien", "dutch": "Néerlandais", "arabic": "Arabe",
	"chinese": "Chinois", "mandarin": "Mandarin", "japanese": "Japonais", "korean": "Coréen",
	"russian": "Russe", "hindi": "Hindi", "bengali": "Bengali", "urdu": "Ourdou", "turkish": "Turc",
	"persian": "Persan", "greek": "Grec", "polish": "Polonais", "swedish": "Suédois",
	"norwegian": "Norvégien", "danish": "Danois", "finnish": "Finnois", "icelandic": "Islandais",
	"irish": "Irlandais", "welsh": "Gallois", "catalan": "Catalan", "basque": "Basque",
	"galician": "Galicien", "romanian": "Roumain", "hungarian": "Hongrois", "czech": "Tchèque",
	"slovak": "Slovaque", "slovene": "Slovène", "slovenian": "Slovène", "croatian": "Croate",
	"serbian": "Serbe", "bosnian": "Bosnien", "bulgarian": "Bulgare", "ukrainian": "Ukrainien",
	"albanian": "Albanais", "hebrew": "Hébreu", "swahili": "Swahili", "wolof": "Wolof",
	"berber": "Berbère", "amharic": "Amharique", "malay": "Malais", "indonesian": "Indonésien",
	"thai": "Thaï", "vietnamese": "Vietnamien", "filipino": "Filipino", "tamil": "Tamoul",
	"latin": "Latin", "luxembourgish": "Luxembourgeois", "maltese": "Maltais", "estonian": "Estonien",
	"latvian": "Letton", "lithuanian": "Lituanien", "armenian": "Arménien", "georgian": "Géorgien",
	"kazakh": "Kazakh", "uzbek": "Ouzbek", "mongolian": "Mongol", "nepali": "Népalais",
	"pashto": "Pachto", "somali": "Somali", "hausa": "Haoussa", "yoruba": "Yoruba", "zulu": "Zoulou",
	"afrikaans": "Afrikaans", "haitian creole": "Créole haïtien", "quechua": "Quechua",
	"guarani": "Guarani", "aymara": "Aymara", "aranese": "Aranais", "occitan": "Occitan",
}
