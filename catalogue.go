package main

// catalogue.go : le « cerveau ». Il reçoit la liste complète des pays et la
// réduit selon la demande du visiteur. Tout est fait en Go (pas par l'API) :
//   - recherche sur 2 propriétés (nom + capitale), sans tenir compte des majuscules
//   - 2 filtres combinables : région (texte) et population minimale (numérique)
//   - 2 tris : par nom et par population (croissant / décroissant)
//   - pagination : 10, 20 ou 30 pays par page

import (
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// Les tris acceptés, avec leur libellé affiché dans le formulaire.
var TrisAutorises = []Option{
	{"nom_asc", "Nom (A → Z)"},
	{"nom_desc", "Nom (Z → A)"},
	{"pop_desc", "Population (la plus grande)"},
	{"pop_asc", "Population (la plus petite)"},
}

// Les tailles de page acceptées.
var TaillesPage = []int{10, 20, 30}

// Traduction française des régions renvoyées par l'API.
var regionsFR = map[string]string{
	"Africa":     "Afrique",
	"Americas":   "Amériques",
	"Asia":       "Asie",
	"Europe":     "Europe",
	"Oceania":    "Océanie",
	"Antarctic":  "Antarctique",
	"Antarctica": "Antarctique",
}

// RegionFR renvoie le nom français d'une région (ou le nom d'origine).
func RegionFR(region string) string {
	if fr, ok := regionsFR[region]; ok {
		return fr
	}
	if region == "" {
		return "—"
	}
	return region
}

// Option : une valeur de <select> et son texte.
type Option struct {
	Valeur string
	Texte  string
}

// Filtres : ce que le visiteur a demandé (lu dans l'URL).
type Filtres struct {
	Recherche string
	Region    string
	PopMin    int64
	Tri       string
	Page      int
	ParPage   int
}

// ErrParametre : un paramètre de l'URL est invalide → page 400.
var ErrParametre = errors.New("paramètre invalide")

// LireFiltres lit et vérifie les paramètres de l'URL.
// Valeurs par défaut : tri par nom, page 1, 10 par page.
func LireFiltres(v url.Values) (Filtres, error) {
	f := Filtres{
		Recherche: strings.TrimSpace(v.Get("q")),
		Region:    strings.TrimSpace(v.Get("region")),
		Tri:       "nom_asc",
		Page:      1,
		ParPage:   10,
	}
	if len([]rune(f.Recherche)) > 60 {
		return f, fmt.Errorf("%w : la recherche fait plus de 60 caractères", ErrParametre)
	}

	if s := strings.TrimSpace(v.Get("pop_min")); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 0 {
			return f, fmt.Errorf("%w : la population minimale doit être un nombre positif", ErrParametre)
		}
		f.PopMin = n
	}

	if s := v.Get("tri"); s != "" {
		if !triValide(s) {
			return f, fmt.Errorf("%w : tri « %s » inconnu", ErrParametre, s)
		}
		f.Tri = s
	}

	if s := v.Get("page"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return f, fmt.Errorf("%w : le numéro de page doit être un entier ≥ 1", ErrParametre)
		}
		f.Page = n
	}

	if s := v.Get("par"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || !tailleValide(n) {
			return f, fmt.Errorf("%w : on peut afficher 10, 20 ou 30 pays par page", ErrParametre)
		}
		f.ParPage = n
	}
	return f, nil
}

func triValide(t string) bool {
	for _, o := range TrisAutorises {
		if o.Valeur == t {
			return true
		}
	}
	return false
}

func tailleValide(n int) bool {
	for _, t := range TaillesPage {
		if t == n {
			return true
		}
	}
	return false
}

// sansAccents remplace les lettres accentuées les plus courantes
// (bibliothèque standard uniquement, pas de paquet externe).
var sansAccents = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ã", "a", "å", "a",
	"ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ì", "i",
	"ô", "o", "ö", "o", "ó", "o", "ò", "o", "õ", "o",
	"ù", "u", "û", "u", "ü", "u", "ú", "u", "ñ", "n", "ÿ", "y",
)

// simplifier met en minuscules et retire les accents : "Sénégal" → "senegal".
// Ainsi « SENEGAL », « sénégal » et « Senegal » donnent le même résultat.
func simplifier(s string) string {
	return sansAccents.Replace(strings.ToLower(s))
}

// Filtrer applique la recherche et les 2 filtres. Les filtres se combinent (ET).
func Filtrer(tous []Pays, f Filtres) []Pays {
	recherche := simplifier(f.Recherche)
	resultat := make([]Pays, 0, len(tous))
	for _, p := range tous {
		if recherche != "" && !correspond(p, recherche) {
			continue
		}
		if f.Region != "" && p.Region != f.Region {
			continue
		}
		if p.Habitants() < f.PopMin {
			continue
		}
		resultat = append(resultat, p)
	}
	return resultat
}

// correspond : la recherche est trouvée dans le nom (français ou anglais) ou la capitale.
// Ainsi « Espagne » et « Spain » trouvent tous les deux le même pays.
func correspond(p Pays, recherche string) bool {
	for _, nom := range []string{p.Nom, p.NomOfficiel, p.Noms.Commun, p.Noms.Officiel} {
		if nom != "" && strings.Contains(simplifier(nom), recherche) {
			return true
		}
	}
	for _, c := range p.Capitales {
		if strings.Contains(simplifier(c), recherche) {
			return true
		}
	}
	return false
}

// Trier range la liste selon le tri demandé. À égalité, on trie par nom.
func Trier(liste []Pays, tri string) {
	nom := func(i int) string { return simplifier(liste[i].Nom) }
	sort.SliceStable(liste, func(i, j int) bool {
		switch tri {
		case "nom_desc":
			return nom(i) > nom(j)
		case "pop_asc":
			if liste[i].Population != liste[j].Population {
				return liste[i].Population < liste[j].Population
			}
		case "pop_desc":
			if liste[i].Population != liste[j].Population {
				return liste[i].Population > liste[j].Population
			}
		}
		return nom(i) < nom(j)
	})
}

// Resultat : ce que la page catalogue affiche.
type Resultat struct {
	Pays          []Pays
	Total         int
	Page          int
	NbPages       int
	Debut, Fin    int
	LienPrecedent string
	LienSuivant   string
	Pages         []LienPage
}

// LienPage : un numéro dans la barre de pagination.
type LienPage struct {
	Numero  int
	URL     string
	Actif   bool
	Ellipse bool
}

// Paginer découpe la liste et prépare les liens. Si la page demandée est trop
// grande, on affiche la dernière page (au lieu d'une page vide).
func Paginer(liste []Pays, f Filtres) Resultat {
	r := Resultat{Total: len(liste)}
	r.NbPages = (len(liste) + f.ParPage - 1) / f.ParPage
	if r.NbPages == 0 {
		r.NbPages = 1
	}
	r.Page = f.Page
	if r.Page > r.NbPages {
		r.Page = r.NbPages
	}
	debut := (r.Page - 1) * f.ParPage
	fin := debut + f.ParPage
	if fin > len(liste) {
		fin = len(liste)
	}
	r.Pays = liste[debut:fin]
	if len(liste) > 0 {
		r.Debut, r.Fin = debut+1, fin
	}

	if r.Page > 1 {
		r.LienPrecedent = f.URL(r.Page - 1)
	}
	if r.Page < r.NbPages {
		r.LienSuivant = f.URL(r.Page + 1)
	}
	// Numéros : 1 … (page-2 à page+2) … dernière
	dernierAjoute := 0
	for n := 1; n <= r.NbPages; n++ {
		if n == 1 || n == r.NbPages || (n >= r.Page-2 && n <= r.Page+2) {
			if dernierAjoute != 0 && n-dernierAjoute > 1 {
				r.Pages = append(r.Pages, LienPage{Ellipse: true})
			}
			r.Pages = append(r.Pages, LienPage{Numero: n, URL: f.URL(n), Actif: n == r.Page})
			dernierAjoute = n
		}
	}
	return r
}

// URL reconstruit l'adresse du catalogue en GARDANT recherche, filtres et tri.
func (f Filtres) URL(page int) string {
	v := url.Values{}
	if f.Recherche != "" {
		v.Set("q", f.Recherche)
	}
	if f.Region != "" {
		v.Set("region", f.Region)
	}
	if f.PopMin > 0 {
		v.Set("pop_min", strconv.FormatInt(f.PopMin, 10))
	}
	v.Set("tri", f.Tri)
	v.Set("par", strconv.Itoa(f.ParPage))
	v.Set("page", strconv.Itoa(page))
	return "/catalogue?" + v.Encode()
}

// RegionsPresentes liste les régions trouvées dans les données (pour le <select>).
func RegionsPresentes(tous []Pays) []Option {
	vues := map[string]bool{}
	var noms []string
	for _, p := range tous {
		if p.Region != "" && !vues[p.Region] {
			vues[p.Region] = true
			noms = append(noms, p.Region)
		}
	}
	sort.Slice(noms, func(i, j int) bool { return RegionFR(noms[i]) < RegionFR(noms[j]) })
	options := make([]Option, len(noms))
	for i, n := range noms {
		options[i] = Option{Valeur: n, Texte: RegionFR(n)}
	}
	return options
}

// ---------- Chiffres de la page d'accueil (calculés par le serveur) ----------

// Statistiques : les chiffres affichés sur l'accueil.
type Statistiques struct {
	NbPays          int
	NbRegions       int
	PopulationTotal int64
	PlusPeuple      Pays
	PlusGrand       Pays
	PlusPetit       Pays
	NbEnclaves      int
	Vedettes        []Pays
}

// CalculerStatistiques parcourt tous les pays une seule fois.
func CalculerStatistiques(tous []Pays) Statistiques {
	s := Statistiques{NbPays: len(tous), NbRegions: len(RegionsPresentes(tous))}
	for i, p := range tous {
		s.PopulationTotal += p.Habitants()
		if p.Enclave {
			s.NbEnclaves++
		}
		if i == 0 || p.Population > s.PlusPeuple.Population {
			s.PlusPeuple = p
		}
		if i == 0 || p.Superficie > s.PlusGrand.Superficie {
			s.PlusGrand = p
		}
		if p.Superficie > 0 && (s.PlusPetit.Superficie == 0 || p.Superficie < s.PlusPetit.Superficie) {
			s.PlusPetit = p
		}
	}
	// 6 pays « vedettes » : les plus peuplés.
	copie := append([]Pays(nil), tous...)
	Trier(copie, "pop_desc")
	if len(copie) > 6 {
		copie = copie[:6]
	}
	s.Vedettes = copie
	return s
}

// trierTextes : petit utilitaire pour api.go.
func trierTextes(t []string) { sort.Strings(t) }
