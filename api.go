package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const champsRESTCountries = "name,cca2,cca3,capital,region,subregion,population,area,languages,currencies,borders,timezones,flags"

// faireRequeteJSON exécute une requête GET et décode le JSON dans cible.
func faireRequeteJSON(cfg Config, endpoint string, cible any) error {
	fullURL := cfg.APIBaseURL + endpoint

	client := &http.Client{
		Timeout: cfg.Timeout,
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, fullURL, nil)
	if err != nil {
		return &APIError{
			StatusCode: http.StatusInternalServerError,
			Message:    "Impossible de préparer la requête vers l'API",
			Err:        err,
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) && urlErr.Timeout() {
			return &APIError{
				StatusCode: http.StatusGatewayTimeout,
				Message:    "Délai d'attente dépassé lors de l'appel à l'API des pays",
				Err:        err,
			}
		}
		return &APIError{
			StatusCode: http.StatusBadGateway,
			Message:    "Service des pays indisponible",
			Err:        err,
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return &APIError{
			StatusCode: http.StatusNotFound,
			Message:    "Ressource introuvable sur l'API des pays",
		}
	}

	if resp.StatusCode >= 400 {
		return &APIError{
			StatusCode: http.StatusBadGateway,
			Message:    fmt.Sprintf("L'API des pays a renvoyé le statut %d", resp.StatusCode),
		}
	}

	if err := json.NewDecoder(resp.Body).Decode(cible); err != nil {
		return &APIError{
			StatusCode: http.StatusBadGateway,
			Message:    "Réponse JSON invalide reçue de l'API des pays",
			Err:        err,
		}
	}

	return nil
}

// mapperPays convertit un objet brut REST Countries vers la structure propre Pays.
func mapperPays(brut countryPayload) Pays {
	nom := strings.TrimSpace(brut.Name.Common)
	if nom == "" {
		nom = strings.TrimSpace(brut.Name.Official)
	}
	if nom == "" {
		nom = strings.TrimSpace(brut.CCA3)
	}

	nomOfficiel := strings.TrimSpace(brut.Name.Official)
	if nomOfficiel == "" {
		nomOfficiel = nom
	}

	capitale := "Aucune"
	if len(brut.Capital) > 0 && strings.TrimSpace(brut.Capital[0]) != "" {
		capitale = strings.TrimSpace(brut.Capital[0])
	}

	region := strings.TrimSpace(brut.Region)
	if region == "" {
		region = "Autre"
	}

	sousRegion := strings.TrimSpace(brut.Subregion)

	langues := make([]string, 0, len(brut.Languages))
	for _, lang := range brut.Languages {
		l := strings.TrimSpace(lang)
		if l != "" {
			langues = append(langues, l)
		}
	}
	slices.Sort(langues)

	monnaies := make([]string, 0, len(brut.Currencies))
	for codeMonnaie, info := range brut.Currencies {
		nomMonnaie := strings.TrimSpace(info.Name)
		symbole := strings.TrimSpace(info.Symbol)
		libelle := nomMonnaie
		if libelle == "" {
			libelle = strings.TrimSpace(codeMonnaie)
		}
		if symbole != "" && libelle != "" {
			libelle = fmt.Sprintf("%s (%s)", libelle, symbole)
		}
		if libelle != "" {
			monnaies = append(monnaies, libelle)
		}
	}
	slices.Sort(monnaies)

	frontieres := make([]string, 0, len(brut.Borders))
	for _, b := range brut.Borders {
		code := strings.ToUpper(strings.TrimSpace(b))
		if code != "" {
			frontieres = append(frontieres, code)
		}
	}
	slices.Sort(frontieres)

	fuseaux := make([]string, 0, len(brut.Timezones))
	for _, tz := range brut.Timezones {
		t := strings.TrimSpace(tz)
		if t != "" {
			fuseaux = append(fuseaux, t)
		}
	}

	drapeauURL := strings.TrimSpace(brut.Flags.SVG)
	if drapeauURL == "" {
		drapeauURL = strings.TrimSpace(brut.Flags.PNG)
	}

	drapeauAlt := strings.TrimSpace(brut.Flags.Alt)
	if drapeauAlt == "" {
		drapeauAlt = "Drapeau de " + nom
	}

	return Pays{
		Code:        strings.ToUpper(strings.TrimSpace(brut.CCA3)),
		Code2:       strings.ToUpper(strings.TrimSpace(brut.CCA2)),
		Nom:         nom,
		NomOfficiel: nomOfficiel,
		Capitale:    capitale,
		Region:      region,
		SousRegion:  sousRegion,
		Population:  brut.Population,
		Superficie:  brut.Area,
		Langues:     langues,
		Monnaies:    monnaies,
		Frontieres:  frontieres,
		Fuseaux:     fuseaux,
		DrapeauURL:  drapeauURL,
		DrapeauAlt:  drapeauAlt,
	}
}

// chargerSecours lit la liste des pays depuis le fichier local de secours.
func chargerSecours(chemin string) ([]Pays, error) {
	data, err := os.ReadFile(chemin)
	if err != nil {
		return nil, &APIError{
			StatusCode: http.StatusBadGateway,
			Message:    "Impossible de charger les données de secours",
			Err:        err,
		}
	}

	var pays []Pays
	if err := json.Unmarshal(data, &pays); err != nil {
		return nil, &APIError{
			StatusCode: http.StatusBadGateway,
			Message:    "Fichier de secours JSON invalide",
			Err:        err,
		}
	}

	return pays, nil
}

// sauvegarderSecours enregistre la liste des pays dans le fichier local de secours.
func sauvegarderSecours(chemin string, pays []Pays) error {
	if len(pays) == 0 {
		return nil
	}

	if dir := filepath.Dir(chemin); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	data, err := json.MarshalIndent(pays, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(chemin, data, 0o644)
}

// recupererTousLesPays récupère tous les pays via l'API ou, en cas d'échec, via data/secours.json.
func recupererTousLesPays(cfg Config) ([]Pays, bool, error) {
	var bruts []countryPayload
	endpoint := "/all?fields=" + url.QueryEscape(champsRESTCountries)

	if err := faireRequeteJSON(cfg, endpoint, &bruts); err != nil {
		secours, errSecours := chargerSecours(cfg.SecoursPath)
		if errSecours != nil {
			return nil, false, err
		}
		return secours, true, nil
	}

	pays := make([]Pays, 0, len(bruts))
	for _, b := range bruts {
		p := mapperPays(b)
		if p.Code != "" || p.Nom != "" {
			pays = append(pays, p)
		}
	}

	_ = sauvegarderSecours(cfg.SecoursPath, pays)
	return pays, false, nil
}

// recupererPaysParCode récupère un pays précis à partir de son code (alpha-2 ou alpha-3).
func recupererPaysParCode(cfg Config, code string) (Pays, error) {
	nettoye := strings.ToUpper(strings.TrimSpace(code))
	if nettoye == "" || (len(nettoye) != 2 && len(nettoye) != 3) {
		return Pays{}, &APIError{
			StatusCode: http.StatusBadRequest,
			Message:    "Code pays invalide (attendu : 2 ou 3 lettres)",
		}
	}

	var bruts []countryPayload
	endpoint := fmt.Sprintf("/alpha/%s?fields=%s", url.PathEscape(nettoye), url.QueryEscape(champsRESTCountries))

	if err := faireRequeteJSON(cfg, endpoint, &bruts); err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return Pays{}, &APIError{
				StatusCode: http.StatusNotFound,
				Message:    fmt.Sprintf("Aucun pays trouvé pour le code %s", nettoye),
			}
		}

		// Repli éventuel sur le fichier de secours si l'API est indisponible.
		if secours, errSecours := chargerSecours(cfg.SecoursPath); errSecours == nil {
			for _, p := range secours {
				if p.Code == nettoye || p.Code2 == nettoye {
					return p, nil
				}
			}
		}

		return Pays{}, err
	}

	if len(bruts) == 0 {
		return Pays{}, &APIError{
			StatusCode: http.StatusNotFound,
			Message:    fmt.Sprintf("Aucun pays trouvé pour le code %s", nettoye),
		}
	}

	return mapperPays(bruts[0]), nil
}

// recupererPaysParRegion récupère les pays appartenant à une région donnée.
func recupererPaysParRegion(cfg Config, region string) ([]Pays, error) {
	nettoyee := strings.TrimSpace(region)
	if nettoyee == "" {
		return nil, &APIError{
			StatusCode: http.StatusBadRequest,
			Message:    "La région ne peut pas être vide",
		}
	}

	var bruts []countryPayload
	endpoint := fmt.Sprintf("/region/%s?fields=%s", url.PathEscape(nettoyee), url.QueryEscape(champsRESTCountries))

	if err := faireRequeteJSON(cfg, endpoint, &bruts); err != nil {
		return nil, err
	}

	pays := make([]Pays, 0, len(bruts))
	for _, b := range bruts {
		pays = append(pays, mapperPays(b))
	}

	return pays, nil
}

// recupererPaysParListeCodes récupère plusieurs pays à partir d'une liste de codes (ex. pays frontaliers).
func recupererPaysParListeCodes(cfg Config, codes []string) ([]Pays, error) {
	propres := make([]string, 0, len(codes))
	for _, c := range codes {
		n := strings.ToUpper(strings.TrimSpace(c))
		if n != "" {
			propres = append(propres, n)
		}
	}

	if len(propres) == 0 {
		return []Pays{}, nil
	}

	var bruts []countryPayload
	endpoint := fmt.Sprintf("/alpha?codes=%s&fields=%s",
		url.QueryEscape(strings.Join(propres, ",")),
		url.QueryEscape(champsRESTCountries),
	)

	if err := faireRequeteJSON(cfg, endpoint, &bruts); err != nil {
		return nil, err
	}

	pays := make([]Pays, 0, len(bruts))
	for _, b := range bruts {
		pays = append(pays, mapperPays(b))
	}

	return pays, nil
}
