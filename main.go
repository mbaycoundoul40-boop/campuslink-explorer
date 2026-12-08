package main

// main.go : le point d'entrée. Il charge la configuration, les templates,
// déclare les routes du site et démarre le serveur web.
//
// Routes du site :
//   GET  /               accueil (chiffres + graphique)
//   GET  /catalogue      liste avec recherche, filtres, tri, pagination
//   GET  /element?code=  fiche détaillée d'un pays
//   GET  /favoris        page des favoris (Niveau +)
//   POST /favoris        ajouter un favori      (champ code)
//   POST /favoris/retirer retirer un favori     (champ code)
//   GET  /apropos        l'équipe et le journal de bord
//   GET  /graphique.svg  graphique généré par le serveur
//   GET  /static/...     fichiers CSS
//   tout le reste        page 404

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// App regroupe ce dont les pages ont besoin.
type App struct {
	api     *ClientAPI
	meteo   *ClientMeteo   // 2e API : Open-Meteo
	loisirs *ClientLoisirs // 3e API : Wikipédia (lieux à visiter)
	pages   map[string]*template.Template
	favoris *Favoris
}

// Vue : les données envoyées à chaque template.
type Vue struct {
	Titre   string
	Actif   string // menu à mettre en surbrillance
	Donnees any
	Annee   int
}

func main() {
	if err := chargerEnv(".env"); err != nil {
		log.Println("lecture du fichier .env :", err)
	}
	cle := lireEnv("RESTCOUNTRIES_KEY", "")
	if cle == "" {
		log.Println("ATTENTION : RESTCOUNTRIES_KEY est vide. Copiez .env.example en .env et mettez votre clé.")
	}
	base := lireEnv("RESTCOUNTRIES_URL", "https://api.restcountries.com")
	port := lireEnv("PORT", "8080")

	pages, err := chargerTemplates("templates")
	if err != nil {
		log.Fatal("templates : ", err) // sans templates le site ne peut pas fonctionner
	}
	favoris, err := ChargerFavoris(filepath.Join("data", "favoris.json"))
	if err != nil {
		log.Fatal("favoris : ", err)
	}

	app := &App{
		api:     NouveauClient(base, cle, 8*time.Second, 10*time.Minute),
		meteo:   NouveauClientMeteo(lireEnv("METEO_URL", "https://api.open-meteo.com"), 4*time.Second),
		loisirs: NouveauClientLoisirs(lireEnv("WIKIPEDIA_URL", "https://fr.wikipedia.org"), 5*time.Second),
		pages:   pages,
		favoris: favoris,
	}

	serveur := &http.Server{
		Addr:              ":" + port,
		Handler:           journal(recuperation(app.routes(), app)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("CampusLink Explorer : http://localhost:%s", port)
	log.Fatal(serveur.ListenAndServe())
}

// routes déclare toutes les adresses du site (motifs Go 1.22 : "MÉTHODE /chemin").
func (app *App) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", fichiersSansListe(http.Dir("static"))))
	mux.HandleFunc("GET /{$}", app.accueil) // {$} = exactement "/"
	mux.HandleFunc("GET /catalogue", app.catalogue)
	mux.HandleFunc("GET /element", app.element)
	mux.HandleFunc("GET /favoris", app.pageFavoris)
	mux.HandleFunc("POST /favoris", app.ajouterFavori)
	mux.HandleFunc("POST /favoris/retirer", app.retirerFavori)
	mux.HandleFunc("GET /apropos", app.apropos)
	mux.HandleFunc("GET /graphique.svg", app.graphique)
	mux.HandleFunc("/", app.introuvable) // toute autre adresse → 404
	return mux
}

// ---------- Templates ----------

// fonctions utilisables dans les templates.
var fonctions = template.FuncMap{
	"nombre":   formaterNombre,
	"decimal":  formaterDecimal,
	"regionFR": RegionFR,
	"joindre":  strings.Join,
}

// chargerTemplates associe chaque page à base.html (le squelette commun).
func chargerTemplates(dossier string) (map[string]*template.Template, error) {
	pages := map[string]*template.Template{}
	noms := []string{"accueil", "catalogue", "fiche", "favoris", "apropos", "erreur"}
	for _, nom := range noms {
		t, err := template.New(nom).Funcs(fonctions).ParseFiles(
			filepath.Join(dossier, "base.html"),
			filepath.Join(dossier, nom+".html"),
		)
		if err != nil {
			return nil, fmt.Errorf("%s.html : %w", nom, err)
		}
		pages[nom] = t
	}
	return pages, nil
}

// afficher remplit un template dans un tampon AVANT d'écrire la réponse :
// si le template plante, le visiteur ne reçoit pas une page coupée en deux.
func (app *App) afficher(w http.ResponseWriter, code int, page string, vue Vue) {
	vue.Annee = time.Now().Year()
	var tampon bytes.Buffer
	t, ok := app.pages[page]
	if !ok {
		http.Error(w, "page inconnue", http.StatusInternalServerError)
		return
	}
	if err := t.ExecuteTemplate(&tampon, "base", vue); err != nil {
		log.Printf("template %s : %v", page, err)
		http.Error(w, "Erreur interne du serveur", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	tampon.WriteTo(w)
}

// ---------- Pages d'erreur (400, 404, 502) ----------

// PageErreur : ce qu'affiche erreur.html.
type PageErreur struct {
	Code    int
	Titre   string
	Message string
}

func (app *App) erreur(w http.ResponseWriter, code int, titre, message string) {
	app.afficher(w, code, "erreur", Vue{
		Titre:   fmt.Sprintf("Erreur %d", code),
		Donnees: PageErreur{Code: code, Titre: titre, Message: message},
	})
}

func (app *App) introuvable(w http.ResponseWriter, r *http.Request) {
	app.erreur(w, http.StatusNotFound, "Page introuvable",
		"L'adresse « "+r.URL.Path+" » n'existe pas sur CampusLink Explorer.")
}

// erreurAPI choisit la bonne page selon l'erreur renvoyée par api.go.
func (app *App) erreurAPI(w http.ResponseWriter, err error) {
	log.Println("API :", err)
	switch {
	case errors.Is(err, ErrIntrouvable):
		app.erreur(w, http.StatusNotFound, "Pays introuvable", "Aucun pays ne correspond à ce code.")
	case errors.Is(err, ErrDelai):
		// Niveau + : on distingue le délai dépassé (504) des autres pannes de l'API (502).
		app.erreur(w, http.StatusGatewayTimeout, "L'API ne répond pas à temps", "REST Countries a mis trop de temps à répondre. Réessayez dans un instant.")
	case errors.Is(err, ErrCle):
		app.erreur(w, http.StatusBadGateway, "Clé API refusée", "La clé RESTCOUNTRIES_KEY du fichier .env est absente ou invalide.")
	case errors.Is(err, ErrQuota):
		app.erreur(w, http.StatusBadGateway, "Trop de requêtes", "La limite de l'API est atteinte. Réessayez dans quelques secondes.")
	default:
		app.erreur(w, http.StatusBadGateway, "Service de données indisponible", "Impossible de récupérer les données de REST Countries pour le moment.")
	}
}

// ---------- Les pages ----------

// accueil : présente l'univers et des chiffres calculés par le serveur.
func (app *App) accueil(w http.ResponseWriter, r *http.Request) {
	tous, err := app.api.TousLesPays(r.Context())
	if err != nil {
		app.erreurAPI(w, err)
		return
	}
	app.afficher(w, http.StatusOK, "accueil", Vue{
		Titre: "Accueil", Actif: "accueil",
		Donnees: struct {
			Stats   Statistiques
			Regions []Barre
		}{CalculerStatistiques(tous), CompterParRegion(tous)},
	})
}

// DonneesCatalogue : ce qu'affiche catalogue.html.
type DonneesCatalogue struct {
	Filtres  Filtres
	Resultat Resultat
	Regions  []Option
	Tris     []Option
	Tailles  []int
}

// catalogue : lit les filtres, récupère tous les pays, filtre, trie, pagine.
func (app *App) catalogue(w http.ResponseWriter, r *http.Request) {
	f, err := LireFiltres(r.URL.Query())
	if err != nil {
		app.erreur(w, http.StatusBadRequest, "Paramètre invalide", err.Error())
		return
	}
	tous, err := app.api.TousLesPays(r.Context())
	if err != nil {
		app.erreurAPI(w, err)
		return
	}
	regions := RegionsPresentes(tous)
	if f.Region != "" && !regionConnue(regions, f.Region) {
		app.erreur(w, http.StatusBadRequest, "Paramètre invalide", "La région « "+f.Region+" » n'existe pas.")
		return
	}

	liste := Filtrer(tous, f) // Filtrer crée une nouvelle liste : le cache n'est jamais modifié
	Trier(liste, f.Tri)
	app.afficher(w, http.StatusOK, "catalogue", Vue{
		Titre: "Catalogue", Actif: "catalogue",
		Donnees: DonneesCatalogue{
			Filtres: f, Resultat: Paginer(liste, f),
			Regions: regions, Tris: TrisAutorises, Tailles: TaillesPage,
		},
	})
}

func regionConnue(regions []Option, region string) bool {
	for _, o := range regions {
		if o.Valeur == region {
			return true
		}
	}
	return false
}

// codeValide : exactement 3 lettres (ex. SEN, FRA, ESP).
var codeValide = regexp.MustCompile(`^[A-Z]{3}$`)

// lireCode récupère et vérifie un code pays.
func lireCode(valeur string) (string, bool) {
	code := strings.ToUpper(strings.TrimSpace(valeur))
	return code, codeValide.MatchString(code)
}

// DonneesFiche : ce qu'affiche fiche.html.
type DonneesFiche struct {
	Pays          Pays
	Voisins       []Pays
	MemeRegion    []Pays
	EstFavori     bool
	Avertissement string
	Meteo         *Meteo          // nil si la météo n'a pas pu être chargée
	Loisirs       []GroupeLoisirs // vide si Wikipédia n'a pas répondu
}

// element : la fiche d'un pays (route de détail de l'API + voisins + région).
func (app *App) element(w http.ResponseWriter, r *http.Request) {
	code, ok := lireCode(r.URL.Query().Get("code"))
	if !ok {
		app.erreur(w, http.StatusBadRequest, "Paramètre invalide",
			"Le paramètre « code » doit contenir 3 lettres, par exemple /element?code=SEN.")
		return
	}
	ctx, annuler := context.WithTimeout(r.Context(), 15*time.Second)
	defer annuler()

	pays, err := app.api.PaysParCode(ctx, code)
	if err != nil {
		app.erreurAPI(w, err)
		return
	}
	d := DonneesFiche{Pays: pays, EstFavori: app.favoris.Contient(code)}

	// Voisins et même région : si ces appels échouent, on affiche quand même la fiche.
	if d.Voisins, err = app.api.Voisins(ctx, code); err != nil {
		log.Println("voisins :", err)
		d.Avertissement = "Certaines informations complémentaires n'ont pas pu être chargées."
	}
	region, err := app.api.MemeRegion(ctx, pays.Region)
	if err != nil {
		log.Println("même région :", err)
		d.Avertissement = "Certaines informations complémentaires n'ont pas pu être chargées."
	}
	dejaAffiche := map[string]bool{code: true} // on n'affiche pas deux fois un voisin
	for _, v := range d.Voisins {
		dejaAffiche[v.Codes.Alpha3] = true
	}
	for _, p := range region {
		if !dejaAffiche[p.Codes.Alpha3] && len(d.MemeRegion) < 8 {
			d.MemeRegion = append(d.MemeRegion, p)
		}
	}

	// Deux API enchaînées : coordonnées de la capitale (REST Countries) → météo (Open-Meteo).
	// Si la météo ne répond pas, on n'affiche simplement pas ce bloc.
	if pays.CapOK {
		if m, err := app.meteo.MeteoActuelle(ctx, pays.CapLat, pays.CapLng); err == nil {
			d.Meteo = &m
		} else {
			log.Println("météo :", err)
		}
		// Loisirs autour de la capitale (Wikipédia). En cas d'échec, la section est simplement cachée.
		if l, err := app.loisirs.LoisirsAutour(ctx, pays.CapLat, pays.CapLng); err == nil {
			d.Loisirs = l
		} else {
			log.Println("loisirs :", err)
		}
	}

	app.afficher(w, http.StatusOK, "fiche", Vue{Titre: pays.Nom, Actif: "catalogue", Donnees: d})
}

// pageFavoris : affiche les pays enregistrés en favori.
func (app *App) pageFavoris(w http.ResponseWriter, r *http.Request) {
	codes := app.favoris.Liste()
	var liste []Pays
	if len(codes) > 0 {
		tous, err := app.api.TousLesPays(r.Context())
		if err != nil {
			app.erreurAPI(w, err)
			return
		}
		voulu := map[string]bool{}
		for _, c := range codes {
			voulu[c] = true
		}
		for _, p := range tous {
			if voulu[p.Codes.Alpha3] {
				liste = append(liste, p)
			}
		}
		Trier(liste, "nom_asc")
	}
	app.afficher(w, http.StatusOK, "favoris", Vue{Titre: "Mes favoris", Actif: "favoris", Donnees: liste})
}

// ajouterFavori : formulaire POST depuis la fiche. On vérifie que le pays existe.
func (app *App) ajouterFavori(w http.ResponseWriter, r *http.Request) {
	code, ok := lireCode(r.FormValue("code"))
	if !ok {
		app.erreur(w, http.StatusBadRequest, "Paramètre invalide", "Code pays invalide.")
		return
	}
	if _, err := app.api.PaysParCode(r.Context(), code); err != nil {
		app.erreurAPI(w, err)
		return
	}
	if err := app.favoris.Ajouter(code); err != nil {
		log.Println("favoris :", err)
		app.erreur(w, http.StatusInternalServerError, "Enregistrement impossible", "Le favori n'a pas pu être enregistré.")
		return
	}
	// 303 : après un POST, on redirige vers une page GET (évite le double envoi en actualisant).
	http.Redirect(w, r, "/element?code="+code, http.StatusSeeOther)
}

// retirerFavori : formulaire POST depuis la fiche ou la page favoris.
func (app *App) retirerFavori(w http.ResponseWriter, r *http.Request) {
	code, ok := lireCode(r.FormValue("code"))
	if !ok {
		app.erreur(w, http.StatusBadRequest, "Paramètre invalide", "Code pays invalide.")
		return
	}
	if err := app.favoris.Retirer(code); err != nil {
		log.Println("favoris :", err)
		app.erreur(w, http.StatusInternalServerError, "Enregistrement impossible", "Le favori n'a pas pu être retiré.")
		return
	}
	retour := "/favoris"
	if r.FormValue("retour") == "fiche" {
		retour = "/element?code=" + code
	}
	http.Redirect(w, r, retour, http.StatusSeeOther)
}

// apropos : l'équipe et le journal de bord (contenu dans le template).
func (app *App) apropos(w http.ResponseWriter, r *http.Request) {
	app.afficher(w, http.StatusOK, "apropos", Vue{Titre: "À propos", Actif: "apropos"})
}

// graphique : renvoie le SVG calculé par le serveur.
func (app *App) graphique(w http.ResponseWriter, r *http.Request) {
	tous, err := app.api.TousLesPays(r.Context())
	if err != nil {
		log.Println("graphique :", err)
		tous = nil // on renvoie quand même un SVG (« Aucune donnée »), jamais une image cassée
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "max-age=300")
	w.Write(GraphiqueSVG(CompterParRegion(tous)))
}

// ---------- Middlewares : robustesse et journal ----------

// recuperation : si une page panique, le serveur NE S'ARRÊTE PAS ; on affiche une erreur 500.
func recuperation(suivant http.Handler, app *App) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Printf("PANIC %s %s : %v", r.Method, r.URL.Path, v)
				app.erreur(w, http.StatusInternalServerError, "Erreur interne", "Un problème inattendu est survenu.")
			}
		}()
		// En-têtes de sécurité de base.
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		suivant.ServeHTTP(w, r)
	})
}

// enregistreur retient le code HTTP renvoyé, pour l'afficher dans le journal.
type enregistreur struct {
	http.ResponseWriter
	code int
}

func (e *enregistreur) WriteHeader(code int) {
	e.code = code
	e.ResponseWriter.WriteHeader(code)
}

// journal affiche chaque requête dans le terminal : méthode, adresse, code, durée.
func journal(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		debut := time.Now()
		e := &enregistreur{ResponseWriter: w, code: http.StatusOK}
		suivant.ServeHTTP(e, r)
		log.Printf("%s %s → %d (%s)", r.Method, r.URL.RequestURI(), e.code, time.Since(debut).Round(time.Millisecond))
	})
}

// fichiersSansListe sert les fichiers statiques mais refuse de lister un dossier.
func fichiersSansListe(dossier http.FileSystem) http.Handler {
	serveur := http.FileServer(dossier)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "" || strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		serveur.ServeHTTP(w, r)
	})
}

// ---------- Mise en forme des nombres ----------

// formaterNombre : 18032473 → "18 032 473".
func formaterNombre(v any) string {
	var n int64
	switch x := v.(type) {
	case int:
		n = int64(x)
	case int64:
		n = x
	case float64:
		n = int64(x)
	default:
		return fmt.Sprint(v)
	}
	signe := ""
	if n < 0 {
		signe, n = "-", -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune('\u202f') // espace insécable fine, comme en français
		}
		b.WriteRune(c)
	}
	return signe + b.String()
}

// formaterDecimal : 93.456 → "93,5".
func formaterDecimal(f float64) string {
	return strings.Replace(strconv.FormatFloat(f, 'f', 1, 64), ".", ",", 1)
}
