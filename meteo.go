package main

// meteo.go (Niveau + « deux API enchaînées ») :
// REST Countries donne les coordonnées de la capitale, puis l'API publique
// Open-Meteo (sans clé) donne la météo actuelle à ces coordonnées.
//   GET https://api.open-meteo.com/v1/forecast?latitude=…&longitude=…&current=temperature_2m,wind_speed_10m,weather_code

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Meteo : la météo actuelle (même forme que dans le TP de la séance 1).
type Meteo struct {
	Actuelle struct {
		Heure       string  `json:"time"`
		Temperature float64 `json:"temperature_2m"`
		Vent        float64 `json:"wind_speed_10m"`
		Code        int     `json:"weather_code"`
	} `json:"current"`
}

// Description : le code météo WMO traduit en français, avec un pictogramme.
func (m Meteo) Description() string {
	c := m.Actuelle.Code
	switch {
	case c == 0:
		return "☀️ Ciel dégagé"
	case c <= 2:
		return "🌤️ Peu nuageux"
	case c == 3:
		return "☁️ Couvert"
	case c == 45 || c == 48:
		return "🌫️ Brouillard"
	case c >= 51 && c <= 57:
		return "🌦️ Bruine"
	case c >= 61 && c <= 67:
		return "🌧️ Pluie"
	case c >= 71 && c <= 77:
		return "❄️ Neige"
	case c >= 80 && c <= 82:
		return "🌧️ Averses"
	case c >= 85 && c <= 86:
		return "🌨️ Averses de neige"
	case c >= 95:
		return "⛈️ Orage"
	}
	return "Météo variable"
}

// HeureLocale : "2026-12-08T14:00" → "14:00".
func (m Meteo) HeureLocale() string {
	if i := strings.Index(m.Actuelle.Heure, "T"); i >= 0 {
		return m.Actuelle.Heure[i+1:]
	}
	return m.Actuelle.Heure
}

// ClientMeteo appelle Open-Meteo avec un délai maximal court :
// si la météo ne répond pas, la fiche s'affiche quand même, sans météo.
type ClientMeteo struct {
	base string
	http *http.Client
}

func NouveauClientMeteo(base string, delai time.Duration) *ClientMeteo {
	return &ClientMeteo{base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: delai}}
}

// MeteoActuelle renvoie la météo actuelle à des coordonnées.
func (c *ClientMeteo) MeteoActuelle(ctx context.Context, lat, lng float64) (Meteo, error) {
	var m Meteo
	if c == nil {
		return m, errors.New("météo désactivée")
	}
	params := url.Values{}
	params.Set("latitude", strconv.FormatFloat(lat, 'f', 4, 64))
	params.Set("longitude", strconv.FormatFloat(lng, 'f', 4, 64))
	params.Set("current", "temperature_2m,wind_speed_10m,weather_code")
	params.Set("timezone", "auto") // heure locale du pays

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/v1/forecast?"+params.Encode(), nil)
	if err != nil {
		return m, err
	}
	rep, err := c.http.Do(req)
	if err != nil {
		var errReseau net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &errReseau) && errReseau.Timeout()) {
			return m, ErrDelai
		}
		return m, fmt.Errorf("%w : %v", ErrServeur, err)
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		return m, fmt.Errorf("%w : la météo a répondu %d", ErrServeur, rep.StatusCode)
	}
	corps, err := io.ReadAll(io.LimitReader(rep.Body, 1<<20))
	if err != nil {
		return m, fmt.Errorf("%w : %v", ErrReponse, err)
	}
	if err := json.Unmarshal(corps, &m); err != nil {
		return m, fmt.Errorf("%w : %v", ErrReponse, err)
	}
	return m, nil
}
