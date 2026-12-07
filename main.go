package main

import (
	"bytes"
	"errors"
	"html/template"
	"log"
	"net/http"
	"regexp"
)

// Un code pays valide = 3 lettres (ex : MAR).
var codeValide = regexp.MustCompile(`^[A-Za-z]{3}$`)

// cfg est la configuration chargée au démarrage (port, URL de l'API, délai maximal...).
var cfg Config

// page charge un template, l'exécute dans un tampon, puis l'envoie avec le bon code HTTP.
func page(w http.ResponseWriter, statut int, fichier string, donnees any) {
	tmpl, err := template.ParseFiles("templates/base.html", "templates/"+fichier)
	if err != nil {
		log.Println(err)
		http.Error(w, "Erreur de template", http.StatusInternalServerError)
		return
	}
	var tampon bytes.Buffer
	if err := tmpl.ExecuteTemplate(&tampon, "base", donnees); err != nil {
		log.Println(err)
		http.Error(w, "Erreur d'affichage de la page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statut)
	_, _ = tampon.WriteTo(w)
}

// erreur affiche la page d'erreur avec le bon code HTTP.
func erreur(w http.ResponseWriter, code int, message string) {
	page(w, code, "erreur.html", map[string]any{"Code": code, "Message": message})
}

// statutDepuisErreur traduit une erreur de api.go en code HTTP et en message lisible.
func statutDepuisErreur(err error) (int, string) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusBadRequest:
			return http.StatusBadRequest, "Requête invalide."
		case http.StatusNotFound:
			return http.StatusNotFound, "Pays introuvable."
		case http.StatusGatewayTimeout:
			return http.StatusGatewayTimeout, "L'API a mis trop de temps à répondre."
		}
	}
	return http.StatusBadGateway, "Les données sont indisponibles pour le moment."
}

// erreurDepuis journalise l'erreur puis affiche la page d'erreur adaptée.
func erreurDepuis(w http.ResponseWriter, err error) {
	log.Println(err)
	code, message := statutDepuisErreur(err)
	erreur(w, code, message)
}

// avertissementSecours renvoie le message à afficher quand on utilise la copie locale.
func avertissementSecours(secours bool) string {
	if secours {
		return "Mode secours : l'API ne répond pas, les données affichées viennent d'une copie locale."
	}
	return ""
}

// accueil affiche le nombre de pays et le graphique SVG du nombre de pays par région.
func accueil(w http.ResponseWriter, r *http.Request) {
	pays, secours, err := recupererTousLesPays(cfg)
	if err != nil {
		erreurDepuis(w, err)
		return
	}
	svg := GenererGraphiqueBarresSVG(PaysParRegion(pays), 600, 300)
	page(w, http.StatusOK, "accueil.html", map[string]any{
		"NbPays":        len(pays),
		"Graphique":     template.HTML(svg),
		"Avertissement": avertissementSecours(secours),
	})
}

// catalogue lit les paramètres (recherche, filtres, tri, page), puis affiche la liste.
func catalogue(w http.ResponseWriter, r *http.Request) {
	filtres, err := LireFiltres(r.URL.Query())
	if err != nil {
		erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	pays, secours, err := recupererTousLesPays(cfg)
	if err != nil {
		erreurDepuis(w, err)
		return
	}
	res := AppliquerCatalogue(pays, filtres)
	res.SourceSecours = secours
	res.Avertissement = avertissementSecours(secours)
	page(w, http.StatusOK, "catalogue.html", map[string]any{
		"R":    res,
		"Prec": res.Filtres.Page - 1,
		"Suiv": res.Filtres.Page + 1,
	})
}

// fiche vérifie le code pays puis affiche les informations correspondantes.
func fiche(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !codeValide.MatchString(code) {
		erreur(w, http.StatusBadRequest, "Code pays invalide : il faut 3 lettres.")
		return
	}
	p, err := recupererPaysParCode(cfg, code)
	if err != nil {
		erreurDepuis(w, err)
		return
	}
	page(w, http.StatusOK, "fiche.html", map[string]any{"Pays": p})
}

// aPropos affiche la page « À propos ».
func aPropos(w http.ResponseWriter, r *http.Request) {
	page(w, http.StatusOK, "apropos.html", nil)
}

// introuvable affiche une erreur 404 si la page n'existe pas.
func introuvable(w http.ResponseWriter, r *http.Request) {
	erreur(w, http.StatusNotFound, "Page introuvable.")
}

// main configure les routes et lance le serveur.
func main() {
	cfg = chargerConfig()

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc("GET /{$}", accueil)
	mux.HandleFunc("GET /pays", catalogue)
	mux.HandleFunc("GET /pays/{code}", fiche)
	mux.HandleFunc("GET /a-propos", aPropos)
	mux.HandleFunc("/", introuvable) // toute autre adresse = 404

	log.Println("Serveur lancé sur http://localhost:" + cfg.Port)
	log.Fatal(http.ListenAndServe(":"+cfg.Port, mux))
}
