package main

// Tests automatiques : lancer avec   go test ./...   (ou go test -v ./...)
// Ils n'utilisent pas Internet : une fausse API (httptest) imite REST Countries v5
// avec 2 pages (100 + 50 pays).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// ---------- Fausse API ----------

// fauxPays fabrique un pays au format JSON de l'API v5.
func fauxPays(i int) map[string]any {
	regions := []string{"Africa", "Europe", "Asia", "Americas", "Oceania"}
	code := fmt.Sprintf("%c%c%c", 'A'+i/676%26, 'A'+i/26%26, 'A'+i%26) // 0 → AAA, 1 → AAB…
	return map[string]any{
		"names": map[string]any{"common": fmt.Sprintf("Country %03d", i), "official": fmt.Sprintf("Republic %03d", i),
			"translations": map[string]any{"fra": map[string]any{"common": fmt.Sprintf("Pays %03d", i), "official": fmt.Sprintf("République %03d", i)}}},
		"codes":      map[string]any{"alpha_2": code[:2], "alpha_3": code},
		"capitals":   []any{map[string]any{"name": fmt.Sprintf("Capitale %03d", i)}},
		"region":     regions[i%len(regions)],
		"population": (i + 1) * 1000,
		"area":       map[string]any{"kilometers": float64(i+1) * 10, "miles": float64(i+1) * 3.9},
		"languages":  []any{map[string]any{"name": "French"}},
		"currencies": map[string]any{"EUR": map[string]any{"name": "Euro"}},
		"flag":       map[string]any{"url_png": "https://flags.example/x.png"},
	}
}

func repondre(w http.ResponseWriter, objets []map[string]any, total, debut int, suite bool) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"data": map[string]any{
			"objects": objets,
			"meta":    map[string]any{"total": total, "count": len(objets), "limit": 100, "offset": debut, "more": suite},
		},
	})
}

// nouvelleFausseAPI démarre la fausse API et compte les appels reçus.
func nouvelleFausseAPI(t *testing.T) (*httptest.Server, *int32) {
	t.Helper()
	var appels int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&appels, 1)
		if r.Header.Get("Authorization") != "Bearer cle-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		chemin := r.URL.Path
		switch {
		case chemin == "/countries/v5":
			debut, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			var objets []map[string]any
			for i := debut; i < 150 && i < debut+100; i++ {
				objets = append(objets, fauxPays(i))
			}
			repondre(w, objets, 150, debut, debut+len(objets) < 150)
		case chemin == "/countries/v5/codes.alpha_3/AAB":
			repondre(w, []map[string]any{fauxPays(1)}, 1, 0, false)
		case chemin == "/countries/v5/codes.alpha_3/VID":
			repondre(w, nil, 0, 0, false) // 200 mais liste vide
		case strings.HasPrefix(chemin, "/countries/v5/borders/"):
			repondre(w, []map[string]any{fauxPays(2), fauxPays(3)}, 2, 0, false)
		case chemin == "/countries/v5/panne500":
			w.WriteHeader(http.StatusInternalServerError)
		case chemin == "/countries/v5/lent":
			time.Sleep(300 * time.Millisecond)
			repondre(w, nil, 0, 0, false)
		case chemin == "/countries/v5/casse":
			w.Write([]byte(`{"data": {"objects": [`)) // JSON coupé
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &appels
}

// ---------- Tests de api.go ----------

func TestTousLesPaysDeuxPages(t *testing.T) {
	srv, appels := nouvelleFausseAPI(t)
	c := NouveauClient(srv.URL, "cle-test", 2*time.Second, time.Minute)

	pays, err := c.TousLesPays(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(pays) != 150 {
		t.Fatalf("attendu 150 pays (100 + 50), obtenu %d", len(pays))
	}
	if *appels != 2 {
		t.Fatalf("attendu 2 appels (2 pages), obtenu %d", *appels)
	}
	if pays[0].Nom != "Pays 000" || pays[0].Noms.Commun != "Country 000" {
		t.Fatalf("nom français mal lu : %q / %q", pays[0].Nom, pays[0].Noms.Commun)
	}
	if pays[0].Capitale() != "Capitale 000" || pays[0].Superficie != 10 || pays[0].Monnaies[0] != "Euro" {
		t.Fatalf("champs mal lus : %+v", pays[0])
	}
}

func TestCacheEviteNouvelAppel(t *testing.T) {
	srv, appels := nouvelleFausseAPI(t)
	c := NouveauClient(srv.URL, "cle-test", 2*time.Second, time.Minute)
	c.TousLesPays(context.Background())
	c.TousLesPays(context.Background())
	if *appels != 2 {
		t.Fatalf("le 2e appel aurait dû venir du cache : %d appels", *appels)
	}
}

func TestPaysParCode(t *testing.T) {
	srv, _ := nouvelleFausseAPI(t)
	c := NouveauClient(srv.URL, "cle-test", 2*time.Second, time.Minute)

	p, err := c.PaysParCode(context.Background(), "AAB")
	if err != nil || p.Nom != "Pays 001" {
		t.Fatalf("détail : %v %+v", err, p)
	}
	if _, err := c.PaysParCode(context.Background(), "VID"); !errors.Is(err, ErrIntrouvable) {
		t.Fatalf("liste vide : attendu ErrIntrouvable, obtenu %v", err)
	}
	if _, err := c.PaysParCode(context.Background(), "XYZ"); !errors.Is(err, ErrIntrouvable) {
		t.Fatalf("404 : attendu ErrIntrouvable, obtenu %v", err)
	}
}

func TestErreursAPI(t *testing.T) {
	srv, _ := nouvelleFausseAPI(t)
	ctx := context.Background()
	c := NouveauClient(srv.URL, "cle-test", 100*time.Millisecond, time.Minute)

	cas := []struct {
		chemin string
		voulu  error
	}{
		{"/countries/v5/panne500", ErrServeur},
		{"/countries/v5/lent", ErrDelai},
		{"/countries/v5/casse", ErrReponse},
		{"/countries/v5/inconnu", ErrIntrouvable},
	}
	for _, cs := range cas {
		if _, err := c.appeler(ctx, cs.chemin, nil); !errors.Is(err, cs.voulu) {
			t.Errorf("%s : attendu %v, obtenu %v", cs.chemin, cs.voulu, err)
		}
	}

	mauvaiseCle := NouveauClient(srv.URL, "fausse", time.Second, time.Minute)
	if _, err := mauvaiseCle.TousLesPays(ctx); !errors.Is(err, ErrCle) {
		t.Errorf("mauvaise clé : attendu ErrCle, obtenu %v", err)
	}
}

func TestAPICoupee(t *testing.T) {
	srv, _ := nouvelleFausseAPI(t)
	adresse := srv.URL
	srv.Close() // l'API est coupée
	c := NouveauClient(adresse, "cle-test", time.Second, time.Minute)
	if _, err := c.TousLesPays(context.Background()); err == nil {
		t.Fatal("une API coupée doit renvoyer une erreur")
	}
}

func TestExtraireNoms(t *testing.T) {
	cas := map[string][]string{
		`["Paris"]`:                             {"Paris"},
		`[{"name":"Dakar","attributes":{}}]`:    {"Dakar"},
		`{"XOF":{"name":"West African franc"}}`: {"West African franc"},
		`[{"name":{"english":"Wolof"}}]`:        {"Wolof"},
		`null`:                                  nil,
	}
	for entree, voulu := range cas {
		obtenu := extraireNoms(json.RawMessage(entree))
		if strings.Join(obtenu, "|") != strings.Join(voulu, "|") {
			t.Errorf("%s : attendu %v, obtenu %v", entree, voulu, obtenu)
		}
	}
}

// ---------- Tests de catalogue.go ----------

func exemple() []Pays {
	creer := func(nom, capitale, region string, pop float64) Pays {
		var p Pays
		p.Noms.Commun, p.Noms.Officiel = nom, "République de "+nom
		p.Nom, p.NomOfficiel = nom, p.Noms.Officiel
		p.Capitales = []string{capitale}
		p.Region, p.Population = region, pop
		return p
	}
	return []Pays{
		creer("Senegal", "Dakar", "Africa", 18_000_000),
		creer("Spain", "Madrid", "Europe", 48_000_000),
		creer("France", "Paris", "Europe", 68_000_000),
		creer("Mali", "Bamako", "Africa", 22_000_000),
		creer("Malta", "Valletta", "Europe", 500_000),
	}
}

func noms(liste []Pays) string {
	var n []string
	for _, p := range liste {
		n = append(n, p.Noms.Commun)
	}
	return strings.Join(n, ",")
}

func TestRechercheNomEtCapitaleSansMajuscules(t *testing.T) {
	if r := noms(Filtrer(exemple(), Filtres{Recherche: "DAKAR"})); r != "Senegal" {
		t.Errorf("recherche par capitale : %s", r)
	}
	if r := noms(Filtrer(exemple(), Filtres{Recherche: "mal"})); r != "Mali,Malta" {
		t.Errorf("recherche par nom : %s", r)
	}
	if r := noms(Filtrer(exemple(), Filtres{Recherche: "Sénégal"})); r != "Senegal" {
		t.Errorf("recherche avec accents : %s", r)
	}
	fr := exemple()
	fr[1].Nom = "Espagne" // nom français, le nom anglais reste "Spain"
	if r := noms(Filtrer(fr, Filtres{Recherche: "espagne"})); r != "Spain" {
		t.Errorf("recherche en français : %s", r)
	}
	if r := noms(Filtrer(fr, Filtres{Recherche: "spain"})); r != "Spain" {
		t.Errorf("recherche en anglais : %s", r)
	}
	if r := Filtrer(exemple(), Filtres{Recherche: "zzz"}); len(r) != 0 {
		t.Errorf("aucun résultat attendu, obtenu %s", noms(r))
	}
}

func TestFiltresCombines(t *testing.T) {
	r := Filtrer(exemple(), Filtres{Region: "Europe", PopMin: 1_000_000})
	if noms(r) != "Spain,France" {
		t.Errorf("Europe + pop ≥ 1 M : %s", noms(r))
	}
	r = Filtrer(exemple(), Filtres{Recherche: "mal", Region: "Africa"})
	if noms(r) != "Mali" {
		t.Errorf("recherche + région : %s", noms(r))
	}
}

func TestTris(t *testing.T) {
	cas := map[string]string{
		"nom_asc":  "France,Mali,Malta,Senegal,Spain",
		"nom_desc": "Spain,Senegal,Malta,Mali,France",
		"pop_desc": "France,Spain,Mali,Senegal,Malta",
		"pop_asc":  "Malta,Senegal,Mali,Spain,France",
	}
	for tri, voulu := range cas {
		l := exemple()
		Trier(l, tri)
		if noms(l) != voulu {
			t.Errorf("%s : attendu %s, obtenu %s", tri, voulu, noms(l))
		}
	}
}

func TestPaginationGardeLesFiltres(t *testing.T) {
	liste := make([]Pays, 45)
	f := Filtres{Recherche: "a b", Region: "Europe", PopMin: 5, Tri: "pop_desc", Page: 2, ParPage: 20}
	r := Paginer(liste, f)
	if len(r.Pays) != 20 || r.NbPages != 3 || r.Debut != 21 || r.Fin != 40 {
		t.Fatalf("page 2 : %d pays, %d pages, %d-%d", len(r.Pays), r.NbPages, r.Debut, r.Fin)
	}
	u, _ := url.Parse(r.LienSuivant)
	q := u.Query()
	if q.Get("page") != "3" || q.Get("q") != "a b" || q.Get("region") != "Europe" ||
		q.Get("pop_min") != "5" || q.Get("tri") != "pop_desc" || q.Get("par") != "20" {
		t.Errorf("le lien suivant perd des paramètres : %s", r.LienSuivant)
	}
	// Page trop grande → dernière page
	f.Page = 99
	if r := Paginer(liste, f); r.Page != 3 || len(r.Pays) != 5 {
		t.Errorf("page 99 : attendu page 3 avec 5 pays, obtenu page %d avec %d", r.Page, len(r.Pays))
	}
}

func TestLireFiltresInvalides(t *testing.T) {
	invalides := []string{"page=0", "page=abc", "par=15", "tri=hasard", "pop_min=-3", "pop_min=beaucoup"}
	for _, q := range invalides {
		v, _ := url.ParseQuery(q)
		if _, err := LireFiltres(v); !errors.Is(err, ErrParametre) {
			t.Errorf("%s devrait être refusé", q)
		}
	}
	v, _ := url.ParseQuery("q=+dakar+&region=Africa&pop_min=1000&tri=pop_asc&page=2&par=30")
	f, err := LireFiltres(v)
	if err != nil || f.Recherche != "dakar" || f.PopMin != 1000 || f.Page != 2 || f.ParPage != 30 {
		t.Errorf("paramètres valides mal lus : %+v %v", f, err)
	}
}

// ---------- Tests des routes (main.go) ----------

func nouvelleApp(t *testing.T, base string) *App {
	t.Helper()
	pages, err := chargerTemplates("templates")
	if err != nil {
		t.Fatal(err)
	}
	fav, _ := ChargerFavoris(filepath.Join(t.TempDir(), "favoris.json"))
	return &App{api: NouveauClient(base, "cle-test", time.Second, time.Minute), pages: pages, favoris: fav}
}

func TestRoutes(t *testing.T) {
	srv, _ := nouvelleFausseAPI(t)
	app := nouvelleApp(t, srv.URL)
	h := recuperation(app.routes(), app)

	cas := []struct {
		methode, adresse string
		code             int
	}{
		{"GET", "/", 200},
		{"GET", "/catalogue", 200},
		{"GET", "/catalogue?q=pays+01&region=Europe&pop_min=1000&tri=pop_desc&par=20&page=1", 200},
		{"GET", "/catalogue?q=introuvable", 200},
		{"GET", "/catalogue?page=abc", 400},
		{"GET", "/catalogue?region=Atlantide", 400},
		{"GET", "/element?code=AAB", 200},
		{"GET", "/element?code=12", 400},
		{"GET", "/element?code=XYZ", 404},
		{"GET", "/apropos", 200},
		{"GET", "/favoris", 200},
		{"GET", "/graphique.svg", 200},
		{"GET", "/static/style.css", 200},
		{"GET", "/nimporte-quoi", 404},
	}
	for _, cs := range cas {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(cs.methode, cs.adresse, nil))
		if rec.Code != cs.code {
			t.Errorf("%s %s : attendu %d, obtenu %d", cs.methode, cs.adresse, cs.code, rec.Code)
		}
	}
}

func TestRoutesAPICoupee(t *testing.T) {
	srv, _ := nouvelleFausseAPI(t)
	adresse := srv.URL
	srv.Close()
	app := nouvelleApp(t, adresse)
	for _, a := range []string{"/", "/catalogue", "/element?code=SEN"} {
		rec := httptest.NewRecorder()
		app.routes().ServeHTTP(rec, httptest.NewRequest("GET", a, nil))
		if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "502") {
			t.Errorf("%s avec API coupée : attendu une page 502, obtenu %d", a, rec.Code)
		}
	}
}

func TestFavoris(t *testing.T) {
	srv, _ := nouvelleFausseAPI(t)
	app := nouvelleApp(t, srv.URL)
	h := app.routes()

	envoyer := func(adresse, code string) int {
		req := httptest.NewRequest("POST", adresse, strings.NewReader("code="+code))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if c := envoyer("/favoris", "AAB"); c != http.StatusSeeOther {
		t.Fatalf("ajout : code %d", c)
	}
	if !app.favoris.Contient("AAB") {
		t.Fatal("AAB devrait être en favori")
	}
	contenu, _ := os.ReadFile(app.favoris.chemin)
	if !strings.Contains(string(contenu), "AAB") {
		t.Fatal("le fichier favoris.json n'a pas été écrit")
	}
	if c := envoyer("/favoris", "XYZ"); c != http.StatusNotFound {
		t.Errorf("pays inexistant : attendu 404, obtenu %d", c)
	}
	envoyer("/favoris/retirer", "AAB")
	if app.favoris.Contient("AAB") {
		t.Fatal("AAB aurait dû être retiré")
	}
}

func TestFormaterNombre(t *testing.T) {
	if s := formaterNombre(18032473.0); s != "18\u202f032\u202f473" {
		t.Errorf("obtenu %q", s)
	}
	if s := formaterDecimal(93.46); s != "93,5" {
		t.Errorf("obtenu %q", s)
	}
}

func TestDelaiDonne504(t *testing.T) {
	app := nouvelleApp(t, "http://localhost:1")
	rec := httptest.NewRecorder()
	app.erreurAPI(rec, ErrDelai)
	if rec.Code != http.StatusGatewayTimeout {
		t.Errorf("délai dépassé : attendu 504, obtenu %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	app.erreurAPI(rec, ErrServeur)
	if rec.Code != http.StatusBadGateway {
		t.Errorf("panne de l'API : attendu 502, obtenu %d", rec.Code)
	}
}

func TestInfosVoyageEtMeteo(t *testing.T) {
	brut := `{"names":{"common":"Spain"},"codes":{"alpha_3":"ESP","alpha_2":"ES"},
		"capitals":[{"name":"Madrid","coordinates":{"lat":40.4,"lng":-3.7}}],
		"languages":[{"name":"Spanish"},{"name":"Catalan"}],
		"currencies":[{"code":"EUR","name":"Euro","symbol":"€"}],
		"calling_codes":["34"],"tlds":[".es"],"cars":{"driving_side":"right"},
		"units":{"measurement_system":"metric"},"date":{"start_of_week":"monday"},
		"memberships":{"eu":true,"schengen":true,"nato":true,"g7":false}}`
	var p Pays
	if err := json.Unmarshal([]byte(brut), &p); err != nil {
		t.Fatal(err)
	}
	p.preparer()
	if !p.CapOK || p.CapLat != 40.4 || p.CapLng != -3.7 {
		t.Errorf("coordonnées de la capitale : %v %v %v", p.CapOK, p.CapLat, p.CapLng)
	}
	if p.IndicatifTexte() != "+34" || p.Conduite() != "À droite" || p.DebutSemaine() != "Lundi" {
		t.Errorf("infos pratiques : %q %q %q", p.IndicatifTexte(), p.Conduite(), p.DebutSemaine())
	}
	if strings.Join(p.Langues, ",") != "Espagnol,Catalan" || p.Monnaies[0] != "Euro (€, EUR)" {
		t.Errorf("langues/monnaies : %v %v", p.Langues, p.Monnaies)
	}
	if strings.Join(p.Organisations(), ",") != "Espace Schengen,OTAN,Union européenne" {
		t.Errorf("organisations : %v", p.Organisations())
	}

	// 2e API (Open-Meteo simulée)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/forecast" || r.URL.Query().Get("latitude") != "40.4000" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"current":{"time":"2026-12-08T22:00","temperature_2m":9.5,"wind_speed_10m":12.1,"weather_code":61}}`))
	}))
	defer srv.Close()
	m, err := NouveauClientMeteo(srv.URL, time.Second).MeteoActuelle(context.Background(), p.CapLat, p.CapLng)
	if err != nil || m.Actuelle.Temperature != 9.5 || m.HeureLocale() != "22:00" || !strings.Contains(m.Description(), "Pluie") {
		t.Errorf("météo : %v %+v", err, m)
	}
	// Météo coupée : erreur, mais pas de plantage
	var coupe *ClientMeteo
	if _, err := coupe.MeteoActuelle(context.Background(), 0, 0); err == nil {
		t.Error("une météo indisponible doit renvoyer une erreur")
	}
}

func TestLoisirsAutour(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/w/api.php" || r.URL.Query().Get("ggscoord") != "40.4000|-3.7000" || r.Header.Get("User-Agent") == "" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"batchcomplete":true,"query":{"pages":[
			{"pageid":1,"title":"Gare d'Atocha","index":1},
			{"pageid":2,"title":"Musée du Prado","index":2,"description":"musée d'art à Madrid","thumbnail":{"source":"https://img/prado.jpg"}},
			{"pageid":3,"title":"Parc du Retiro","index":3},
			{"pageid":4,"title":"Palais royal de Madrid","index":4},
			{"pageid":5,"title":"Théâtre royal","index":5},
			{"pageid":6,"title":"Hôpital La Paz","index":6}]}}`))
	}))
	defer srv.Close()
	groupes, err := NouveauClientLoisirs(srv.URL, time.Second).LoisirsAutour(context.Background(), 40.4, -3.7)
	if err != nil {
		t.Fatal(err)
	}
	var noms []string
	for _, g := range groupes {
		for _, l := range g.Lieux {
			noms = append(noms, g.Nom+":"+l.Titre)
		}
	}
	voulu := "Musées et expositions:Musée du Prado|Monuments et patrimoine:Palais royal de Madrid|Nature et détente:Parc du Retiro|Sorties et spectacles:Théâtre royal"
	if strings.Join(noms, "|") != voulu {
		t.Errorf("loisirs : %v", noms)
	}
	if groupes[0].Lieux[0].Image != "https://img/prado.jpg" || groupes[0].Lieux[0].URL != "https://fr.wikipedia.org/?curid=2" {
		t.Errorf("détails : %+v", groupes[0].Lieux[0])
	}
	// Ancien format (pages indexées par numéro) accepté aussi
	if p := lirePagesWiki(json.RawMessage(`{"7":{"pageid":7,"title":"Zoo de Madrid"}}`)); len(p) != 1 || categorieDe(p[0].Titre) != 3 {
		t.Errorf("ancien format : %+v", p)
	}
}
