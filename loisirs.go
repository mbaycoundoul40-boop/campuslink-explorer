package main

// loisirs.go : « Que faire à … ? » — les loisirs et lieux à visiter autour de la capitale.
//
// 3e API : l'API publique de Wikipédia en français (sans clé).
// On lui donne les coordonnées de la capitale (venant de REST Countries) et elle renvoie
// les articles de lieux situés à moins de 10 km, avec une photo et une courte description :
//   GET https://fr.wikipedia.org/w/api.php?action=query&generator=geosearch
//       &ggscoord=LAT|LON&ggsradius=10000&ggslimit=50
//       &prop=pageimages|description&piprop=thumbnail&pithumbsize=400&format=json&formatversion=2
//
// Notre code Go trie ensuite ces lieux par type de loisir (musées, monuments,
// nature, sorties) grâce à des mots-clés dans leur nom.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Loisir : un lieu à visiter.
type Loisir struct {
	Titre       string
	Description string
	Image       string
	URL         string
}

// GroupeLoisirs : une catégorie de loisirs et ses lieux.
type GroupeLoisirs struct {
	Nom   string
	Icone string
	Lieux []Loisir
}

// categoriesLoisirs : l'ordre d'affichage et les mots-clés qui reconnaissent chaque catégorie
// (cherchés au début des mots du titre, sans accents ni majuscules).
var categoriesLoisirs = []struct {
	nom, icone string
	mots       []string
}{
	{"Musées et expositions", "🏛️", []string{"musee", "museum", "galerie", "pinacotheque", "exposition"}},
	{"Monuments et patrimoine", "🏰", []string{"palais", "chateau", "cathedrale", "basilique", "eglise", "mosquee",
		"temple", "synagogue", "monastere", "abbaye", "monument", "mausolee", "tour ", "arc ", "porte ",
		"pont ", "fort", "citadelle", "forteresse", "place ", "plaza", "medina", "kasbah", "remparts", "pagode"}},
	{"Nature et détente", "🌳", []string{"parc", "jardin", "bois ", "foret", "lac ", "plage", "ile ", "mont ",
		"colline", "cascade", "reserve", "corniche", "promenade", "baie", "lagune"}},
	{"Sorties et spectacles", "🎭", []string{"theatre", "opera", "cinema", "salle ", "stade", "arene", "zoo",
		"aquarium", "marche", "souk", "casino", "auditorium", "philharmonie", "cirque"}},
}

// categorieDe renvoie l'indice de la catégorie d'un lieu, ou -1 s'il ne s'agit pas d'un loisir
// (gare, hôpital, école, rue…).
func categorieDe(titre string) int {
	t := " " + simplifier(titre) + " "
	for i, c := range categoriesLoisirs {
		for _, mot := range c.mots {
			if strings.Contains(t, " "+mot) || strings.Contains(t, "'"+mot) {
				return i
			}
		}
	}
	return -1
}

// ClientLoisirs appelle l'API de Wikipédia avec un délai maximal court.
type ClientLoisirs struct {
	base string
	http *http.Client
}

func NouveauClientLoisirs(base string, delai time.Duration) *ClientLoisirs {
	return &ClientLoisirs{base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: delai}}
}

// pageWiki : un article renvoyé par Wikipédia.
type pageWiki struct {
	PageID      int    `json:"pageid"`
	Titre       string `json:"title"`
	Ordre       int    `json:"index"` // ordre de distance (le plus proche d'abord)
	Description string `json:"description"`
	Miniature   struct {
		Source string `json:"source"`
	} `json:"thumbnail"`
}

// reponseWiki : la réponse de Wikipédia. "pages" est une liste (formatversion=2)
// ou un objet indexé par numéro de page (ancien format) : on accepte les deux.
type reponseWiki struct {
	Query struct {
		Pages json.RawMessage `json:"pages"`
	} `json:"query"`
}

func lirePagesWiki(brut json.RawMessage) []pageWiki {
	var liste []pageWiki
	if json.Unmarshal(brut, &liste) == nil {
		return liste
	}
	var parNumero map[string]pageWiki
	if json.Unmarshal(brut, &parNumero) == nil {
		for _, p := range parNumero {
			liste = append(liste, p)
		}
	}
	return liste
}

// LoisirsAutour renvoie les loisirs groupés par catégorie autour d'un point (4 lieux max par catégorie).
func (c *ClientLoisirs) LoisirsAutour(ctx context.Context, lat, lng float64) ([]GroupeLoisirs, error) {
	if c == nil {
		return nil, errors.New("loisirs désactivés")
	}
	params := url.Values{}
	params.Set("action", "query")
	params.Set("generator", "geosearch")
	params.Set("ggscoord", strconv.FormatFloat(lat, 'f', 4, 64)+"|"+strconv.FormatFloat(lng, 'f', 4, 64))
	params.Set("ggsradius", "10000") // 10 km autour de la capitale
	params.Set("ggslimit", "50")
	params.Set("prop", "pageimages|description")
	params.Set("piprop", "thumbnail")
	params.Set("pithumbsize", "400")
	params.Set("format", "json")
	params.Set("formatversion", "2")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/w/api.php?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	// Wikimédia demande un User-Agent qui identifie l'application.
	req.Header.Set("User-Agent", "CampusLinkExplorer/1.0 (projet etudiant Ynov Nanterre)")

	rep, err := c.http.Do(req)
	if err != nil {
		var errReseau net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &errReseau) && errReseau.Timeout()) {
			return nil, ErrDelai
		}
		return nil, fmt.Errorf("%w : %v", ErrServeur, err)
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w : Wikipédia a répondu %d", ErrServeur, rep.StatusCode)
	}
	corps, err := io.ReadAll(io.LimitReader(rep.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("%w : %v", ErrReponse, err)
	}
	var r reponseWiki
	if err := json.Unmarshal(corps, &r); err != nil {
		return nil, fmt.Errorf("%w : %v", ErrReponse, err)
	}

	pages := lirePagesWiki(r.Query.Pages)
	sort.SliceStable(pages, func(i, j int) bool { return pages[i].Ordre < pages[j].Ordre })

	groupes := make([]GroupeLoisirs, len(categoriesLoisirs))
	for i, c := range categoriesLoisirs {
		groupes[i] = GroupeLoisirs{Nom: c.nom, Icone: c.icone}
	}
	for _, p := range pages {
		i := categorieDe(p.Titre)
		if i < 0 || len(groupes[i].Lieux) >= 4 {
			continue
		}
		groupes[i].Lieux = append(groupes[i].Lieux, Loisir{
			Titre:       p.Titre,
			Description: p.Description,
			Image:       p.Miniature.Source,
			URL:         "https://fr.wikipedia.org/?curid=" + strconv.Itoa(p.PageID),
		})
	}

	// On ne garde que les catégories qui ont au moins un lieu.
	var resultat []GroupeLoisirs
	for _, g := range groupes {
		if len(g.Lieux) > 0 {
			resultat = append(resultat, g)
		}
	}
	return resultat, nil
}
