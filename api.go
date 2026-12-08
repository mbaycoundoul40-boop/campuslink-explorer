package main

// api.go : le « messager ». Il appelle l'API REST Countries (v5) et
// transforme les réponses JSON en structs Go.
//
// Routes de l'API utilisées (4) :
//   1. GET /countries/v5?limit=100&offset=N   → tous les pays (paginé)
//   2. GET /countries/v5/codes.alpha_3/{CODE} → détail d'un pays
//   3. GET /countries/v5/borders/{CODE}       → pays voisins
//   4. GET /countries/v5/region/{REGION}      → pays de la même région

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Erreurs possibles : le serveur les transforme en page 404 ou 502.
var (
	ErrIntrouvable = errors.New("élément introuvable dans l'API")
	ErrServeur     = errors.New("l'API a renvoyé une erreur serveur")
	ErrDelai       = errors.New("l'API n'a pas répondu à temps")
	ErrReponse     = errors.New("réponse de l'API illisible")
	ErrCle         = errors.New("clé API refusée")
	ErrQuota       = errors.New("trop de requêtes envoyées à l'API")
)

// ---------- Les structs Go qui reçoivent le JSON ----------

// Pays : un élément du catalogue. Les tags `json:"..."` font le lien
// entre les noms du JSON et les champs Go.
type Pays struct {
	Noms struct {
		Commun      string `json:"common"`
		Officiel    string `json:"official"`
		Traductions map[string]struct {
			Commun   string `json:"common"`
			Officiel string `json:"official"`
		} `json:"translations"` // clés : codes de langue ISO 639-3 ("fra" = français)
	} `json:"names"`
	Codes struct {
		Alpha2 string `json:"alpha_2"`
		Alpha3 string `json:"alpha_3"`
	} `json:"codes"`
	Region     string          `json:"region"`
	SousRegion string          `json:"subregion"`
	Population float64         `json:"population"`
	Frontieres []string        `json:"borders"`
	Fuseaux    []string        `json:"timezones"`
	Enclave    bool            `json:"landlocked"`
	AireBrute  json.RawMessage `json:"area"`
	Drapeau    struct {
		PNG   string `json:"url_png"`
		SVG   string `json:"url_svg"`
		Emoji string `json:"emoji"`
	} `json:"flag"`
	Liens struct {
		Wikipedia string `json:"wikipedia"`
		Carte     string `json:"open_street_maps"`
	} `json:"links"`

	// Infos pratiques pour un voyageur (voir voyage.go).
	InfosVoyage

	// Champs dont la forme exacte peut varier : on les garde « bruts »
	// puis on en extrait les noms lisibles (voir preparer).
	CapitalesBrut json.RawMessage `json:"capitals"`
	LanguesBrut   json.RawMessage `json:"languages"`
	MonnaiesBrut  json.RawMessage `json:"currencies"`

	// Champs calculés par notre programme (pas dans le JSON).
	Nom         string   `json:"-"` // nom affiché : en français si l'API le fournit
	NomOfficiel string   `json:"-"`
	Capitales   []string `json:"-"`
	Langues     []string `json:"-"`
	Monnaies    []string `json:"-"`
	Superficie  float64  `json:"-"`
}

// preparer remplit les champs calculés après la lecture du JSON.
func (p *Pays) preparer() {
	p.Nom, p.NomOfficiel = p.Noms.Commun, p.Noms.Officiel
	if fr, ok := p.Noms.Traductions["fra"]; ok && fr.Commun != "" {
		p.Nom = fr.Commun // ex. "Spain" → "Espagne"
		if fr.Officiel != "" {
			p.NomOfficiel = fr.Officiel
		}
	}
	p.Noms.Traductions = nil // on ne garde que le français : économise la mémoire
	p.Capitales = extraireNoms(p.CapitalesBrut)
	p.Langues = extraireNoms(p.LanguesBrut)
	p.Monnaies = extraireNoms(p.MonnaiesBrut)
	p.Superficie = lireSuperficie(p.AireBrute)
	p.preparerVoyage()
	p.Codes.Alpha3 = strings.ToUpper(p.Codes.Alpha3)
	if p.Drapeau.PNG == "" && p.Codes.Alpha2 != "" {
		p.Drapeau.PNG = "https://flags.restcountries.com/v5/w320/" + strings.ToLower(p.Codes.Alpha2) + ".png"
	}
}

// Capitale renvoie la capitale principale (ou "—").
func (p Pays) Capitale() string {
	if len(p.Capitales) == 0 {
		return "—"
	}
	return p.Capitales[0]
}

// Habitants renvoie la population en nombre entier.
func (p Pays) Habitants() int64 { return int64(p.Population) }

// Densite renvoie le nombre d'habitants par km² (0 si inconnu).
func (p Pays) Densite() float64 {
	if p.Superficie <= 0 {
		return 0
	}
	return p.Population / p.Superficie
}

// lireSuperficie accepte "area": 1234 ou "area": {"kilometers": 1234, ...}.
func lireSuperficie(brut json.RawMessage) float64 {
	if len(brut) == 0 {
		return 0
	}
	var nombre float64
	if json.Unmarshal(brut, &nombre) == nil {
		return nombre
	}
	var objet struct {
		Kilometres float64 `json:"kilometers"`
	}
	if json.Unmarshal(brut, &objet) == nil {
		return objet.Kilometres
	}
	return 0
}

// extraireNoms récupère des noms lisibles dans un JSON dont la forme peut être :
//   - ["Paris"]                              (liste de textes)
//   - [{"name": "Dakar", ...}]               (liste d'objets)
//   - {"XOF": {"name": "West African CFA franc"}} (objet indexé par code)
func extraireNoms(brut json.RawMessage) []string {
	if len(brut) == 0 || string(brut) == "null" {
		return nil
	}
	var valeur any
	if err := json.Unmarshal(brut, &valeur); err != nil {
		return nil
	}
	var noms []string
	switch v := valeur.(type) {
	case []any:
		for _, element := range v {
			if n := nomDe(element); n != "" {
				noms = append(noms, n)
			}
		}
	case map[string]any:
		// Soit c'est directement un objet avec un nom, soit un dictionnaire par code.
		if n := nomDe(v); n != "" && (v["name"] != nil || v["english"] != nil) {
			return []string{n}
		}
		for code, element := range v {
			n := nomDe(element)
			if n == "" {
				n = code
			}
			noms = append(noms, n)
		}
		trierTextes(noms)
	case string:
		noms = append(noms, v)
	}
	return noms
}

// nomDe cherche un nom lisible dans une valeur JSON quelconque.
func nomDe(valeur any) string {
	switch v := valeur.(type) {
	case string:
		return v
	case map[string]any:
		for _, cle := range []string{"name", "english", "english_name", "name_en", "common"} {
			if n := nomDe(v[cle]); n != "" {
				return n
			}
		}
	}
	return ""
}

// enveloppe : la forme commune de toutes les réponses de l'API v5.
type enveloppe struct {
	Data struct {
		Objets []Pays `json:"objects"`
		Meta   struct {
			Total  int  `json:"total"`
			Nombre int  `json:"count"`
			Limite int  `json:"limit"`
			Debut  int  `json:"offset"`
			Suite  bool `json:"more"`
		} `json:"meta"`
	} `json:"data"`
}

// ---------- Le client de l'API ----------

// ClientAPI garde l'adresse de l'API, la clé et un cache de la liste complète.
type ClientAPI struct {
	base       string
	cle        string
	http       *http.Client
	dureeCache time.Duration

	mu        sync.Mutex
	cache     []Pays
	dateCache time.Time
}

// NouveauClient crée un client avec un délai maximal par appel (timeout).
func NouveauClient(base, cle string, delai, dureeCache time.Duration) *ClientAPI {
	return &ClientAPI{
		base:       strings.TrimRight(base, "/"),
		cle:        cle,
		http:       &http.Client{Timeout: delai},
		dureeCache: dureeCache,
	}
}

// appeler envoie une requête GET et décode la réponse dans une enveloppe.
// C'est ici que sont gérés le délai dépassé, 404, 401/403, 429, 5xx et le JSON cassé.
func (c *ClientAPI) appeler(ctx context.Context, chemin string, params url.Values) (enveloppe, error) {
	var env enveloppe

	adresse := c.base + chemin
	if len(params) > 0 {
		adresse += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, adresse, nil)
	if err != nil {
		return env, fmt.Errorf("préparation de la requête : %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if c.cle != "" {
		req.Header.Set("Authorization", "Bearer "+c.cle) // la clé voyage dans l'en-tête, jamais dans l'URL
	}

	rep, err := c.http.Do(req)
	if err != nil {
		var errReseau net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &errReseau) && errReseau.Timeout()) {
			return env, fmt.Errorf("%w (%s)", ErrDelai, chemin)
		}
		return env, fmt.Errorf("%w : %v", ErrServeur, err)
	}
	defer rep.Body.Close()

	switch {
	case rep.StatusCode == http.StatusNotFound:
		return env, fmt.Errorf("%w (%s)", ErrIntrouvable, chemin)
	case rep.StatusCode == http.StatusUnauthorized || rep.StatusCode == http.StatusForbidden:
		return env, fmt.Errorf("%w (code %d)", ErrCle, rep.StatusCode)
	case rep.StatusCode == http.StatusTooManyRequests:
		return env, ErrQuota
	case rep.StatusCode >= 500:
		return env, fmt.Errorf("%w (code %d)", ErrServeur, rep.StatusCode)
	case rep.StatusCode != http.StatusOK:
		return env, fmt.Errorf("%w (code %d inattendu)", ErrServeur, rep.StatusCode)
	}

	// On limite la taille lue (10 Mo) : protection contre une réponse énorme.
	corps, err := io.ReadAll(io.LimitReader(rep.Body, 10<<20))
	if err != nil {
		var errReseau net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &errReseau) && errReseau.Timeout()) {
			return env, ErrDelai
		}
		return env, fmt.Errorf("%w : %v", ErrReponse, err)
	}
	if err := json.Unmarshal(corps, &env); err != nil {
		return env, fmt.Errorf("%w : %v", ErrReponse, err)
	}
	for i := range env.Data.Objets {
		env.Data.Objets[i].preparer()
	}
	return env, nil
}

// paramsAllege retire les branches lourdes du JSON qu'on n'affiche pas
// (on garde names.translations pour avoir les noms en français).
func paramsAllege() url.Values {
	v := url.Values{}
	v.Set("response_fields_omit", "names.native,demonyms,leaders,descriptions,flag.colors,economy")
	return v
}

// TousLesPays (route 1) récupère tous les pays, page par page (100 par page).
// Le résultat est gardé en cache quelques minutes pour respecter la limite
// de l'API (20 requêtes / 10 s) et rendre le site rapide.
func (c *ClientAPI) TousLesPays(ctx context.Context) ([]Pays, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cache != nil && time.Since(c.dateCache) < c.dureeCache {
		return c.cache, nil
	}

	const parPage = 100
	var tous []Pays
	for debut, tour := 0, 0; tour < 20; tour++ { // 20 tours max : sécurité anti-boucle infinie
		params := paramsAllege()
		params.Set("limit", fmt.Sprint(parPage))
		params.Set("offset", fmt.Sprint(debut))

		env, err := c.appeler(ctx, "/countries/v5", params)
		if err != nil {
			if c.cache != nil { // l'API tombe mais on a encore une ancienne copie : on la garde
				return c.cache, nil
			}
			return nil, err
		}
		tous = append(tous, env.Data.Objets...)
		debut += len(env.Data.Objets)

		// Faut-il demander la page suivante ? On ne se fie pas seulement à "more" :
		// on continue tant que le total annoncé n'est pas atteint.
		meta := env.Data.Meta
		encore := meta.Suite || debut < meta.Total || (meta.Total == 0 && len(env.Data.Objets) == parPage)
		if len(env.Data.Objets) == 0 || !encore {
			break
		}
	}

	c.cache = tous
	c.dateCache = time.Now()
	return tous, nil
}

// PaysParCode (route 2) récupère le détail d'un pays via son code à 3 lettres.
func (c *ClientAPI) PaysParCode(ctx context.Context, code string) (Pays, error) {
	env, err := c.appeler(ctx, "/countries/v5/codes.alpha_3/"+url.PathEscape(code), paramsAllege())
	if err != nil {
		return Pays{}, err
	}
	if len(env.Data.Objets) == 0 {
		return Pays{}, fmt.Errorf("%w (code %s)", ErrIntrouvable, code)
	}
	return env.Data.Objets[0], nil
}

// Voisins (route 3) renvoie les pays qui ont une frontière avec ce pays.
func (c *ClientAPI) Voisins(ctx context.Context, code string) ([]Pays, error) {
	env, err := c.appeler(ctx, "/countries/v5/borders/"+url.PathEscape(code), paramsAllege())
	if errors.Is(err, ErrIntrouvable) {
		return nil, nil // pas de voisin (île) : ce n'est pas une erreur
	}
	if err != nil {
		return nil, err
	}
	return env.Data.Objets, nil
}

// MemeRegion (route 4) renvoie les pays d'une région (ex. "Africa").
func (c *ClientAPI) MemeRegion(ctx context.Context, region string) ([]Pays, error) {
	if region == "" {
		return nil, nil
	}
	params := paramsAllege()
	params.Set("limit", "100")
	env, err := c.appeler(ctx, "/countries/v5/region/"+url.PathEscape(region), params)
	if err != nil {
		return nil, err
	}
	return env.Data.Objets, nil
}
