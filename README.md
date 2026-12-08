# CampusLink Explorer

Site web en **Go** (bibliothèque standard uniquement) qui explore les **pays du monde** à partir de l'API publique **REST Countries**.
Mission FR05 · Développement web et consommation d'API · Ynov Campus Nanterre · soutenance le 10/12/2026.

## 1. Univers, public et fonctions

**Univers :** les pays du monde (environ 250 pays et territoires) : capitale, population, superficie, densité, langues, monnaies, voisins.
**Public visé :** élèves, étudiants et curieux qui veulent comparer et découvrir des pays rapidement.

**Socle réalisé**

- Accueil avec des chiffres calculés par le serveur (nombre de pays, population totale, records) et un **graphique SVG** généré en Go.
- Catalogue : **recherche** sur 2 propriétés (nom + capitale, sans tenir compte des majuscules ni des accents),
  **2 filtres combinables** (région + population minimale, numérique), **2 tris** (nom, population ; croissant / décroissant),
  **pagination** 10 / 20 / 30. Tout est programmé en Go, sans les options de l'API.
- Noms des pays **en français** (traductions fournies par l'API) ; la recherche marche en français **et** en anglais.
- Fiche détaillée d'un pays (route de détail de l'API) avec ses voisins et les pays de la même région.
- Bloc **« Pour voyager »** sur chaque fiche, pensé pour un touriste : météo actuelle dans la capitale, indicatif téléphonique,
  monnaie avec son symbole, langues parlées, côté de conduite, fuseau horaire, unités de mesure, début de la semaine,
  extension des sites internet, organisations (UE, Schengen, ONU…).
- Section **« Que faire à … ? »** sur chaque fiche : les loisirs à moins de 10 km de la capitale (musées, monuments,
  nature et détente, sorties et spectacles), avec photo, courte description et lien vers l'article Wikipédia.
- Page À propos : équipe et journal de bord.
- Pages d'erreur **400**, **404** et **502** ; le serveur ne s'arrête jamais à cause d'une requête.
- Délai maximal (timeout) sur chaque appel ; gestion de 404, 401/403, 429, 5xx, délai dépassé et JSON cassé.
- Sécurité : clé dans `.env` (jamais sur GitHub), `html/template` (anti‑injection), paramètres vérifiés.

**Niveau +**

- **Favoris** : bouton « Ajouter aux favoris » sur chaque fiche, liste commune enregistrée côté serveur dans `data/favoris.json`, page « Favoris ».
- **Cache** : la collection est gardée 10 minutes en mémoire, l'API n'est pas rappelée à chaque page.
- **API enchaînées** : REST Countries donne les coordonnées de la capitale, puis **Open-Meteo** donne la météo actuelle
  à cet endroit, et **Wikipédia** donne les lieux à visiter autour (fiche d'un pays).
- **504** : un délai dépassé renvoie une page **504**, les autres pannes de l'API une page **502**.

**Bonus réalisés**

- **B2 Accessibilité** : lien « Aller au contenu », navigation au clavier avec contour visible (`:focus-visible`), texte alternatif sur chaque image, `aria-label` / `aria-current` sur le menu et la pagination.
- **B7 En-têtes de sécurité et journal** : chaque réponse porte `X-Content-Type-Options`, `X-Frame-Options` et `Referrer-Policy` ; chaque requête est affichée dans le terminal avec son code et sa durée.
- **B9 Tests automatisés** : `go test ./...` vérifie la recherche, les filtres, les tris, la pagination, les erreurs de l'API, les routes et les favoris.
- **En plus** : noms des pays en français, recherche en français et en anglais, sans tenir compte des accents.

## 2. Prérequis et lancement (depuis un clone propre)

- Go **1.22** ou plus récent (`go version`)
- Une clé REST Countries (gratuite sur <https://restcountries.com>)

```bash
git clone <adresse-du-depot>
cd campuslink-explorer
cp .env.example .env          # Windows PowerShell : copy .env.example .env
# ouvrir .env et remplacer votre_cle_ici par votre clé
go run .
```

Ouvrir <http://localhost:8080>. Lancer les tests : `go test ./...` (ou `go test -v ./...`).

Variables du `.env` : `RESTCOUNTRIES_KEY` (obligatoire), `RESTCOUNTRIES_URL` (par défaut `https://api.restcountries.com`), `PORT` (par défaut `8080`), `METEO_URL` (par défaut `https://api.open-meteo.com`), `WIKIPEDIA_URL` (par défaut `https://fr.wikipedia.org`).

## 3. Routes du site

| Méthode | Route | Paramètres | Rôle |
| --- | --- | --- | --- |
| GET | `/` | – | Accueil, chiffres, graphique, 6 pays les plus peuplés |
| GET | `/catalogue` | `q` (texte, 60 car. max), `region` (ex. `Europe`), `pop_min` (entier ≥ 0), `tri` (`nom_asc`, `nom_desc`, `pop_asc`, `pop_desc`), `par` (10, 20, 30), `page` (entier ≥ 1) | Liste filtrée, triée, paginée |
| GET | `/element` | `code` (3 lettres, ex. `SEN`) | Fiche d'un pays |
| GET | `/favoris` | – | Liste des favoris |
| POST | `/favoris` | `code` | Ajoute un favori puis redirige (303) vers la fiche |
| POST | `/favoris/retirer` | `code`, `retour` (facultatif) | Retire un favori |
| GET | `/apropos` | – | Équipe et journal de bord |
| GET | `/graphique.svg` | – | Graphique « pays par région » généré par le serveur |
| GET | `/static/style.css` | – | Feuille de style |
| * | toute autre adresse | – | Page 404 |

Un paramètre invalide (ex. `page=abc`, `par=15`, `tri=hasard`, `region=Atlantide`, `code=12`) renvoie une page **400**.

## 4. API utilisée

**REST Countries v5** – <https://restcountries.com> – base `https://api.restcountries.com/countries/v5`.
Authentification par en-tête `Authorization: Bearer <clé>`. Réponses au format `{"data": {"objects": [...], "meta": {...}}}`.

Routes de l'API exploitées (4) :

1. `GET /countries/v5?limit=100&offset=N` : tous les pays, page par page (mis en cache 10 min).
2. `GET /countries/v5/codes.alpha_3/{CODE}` : détail d'un pays (fiche).
3. `GET /countries/v5/borders/{CODE}` : pays voisins.
4. `GET /countries/v5/region/{REGION}` : pays de la même région.

**Recherche, filtres, tri et pagination sont programmés en Go.** Les paramètres `limit` et `offset` servent seulement à
**récupérer** toute la collection (l'API renvoie 100 pays maximum par appel) ; le découpage en pages affiché sur le site
(10, 20 ou 30) est calculé par notre code dans `catalogue.go`. La route `region/{REGION}` sert uniquement à afficher
« Dans la même région » sur la fiche ; le filtre par région du catalogue est fait en Go.

**2e API : Open-Meteo** – <https://open-meteo.com> – sans clé, usage non commercial autorisé.
Route utilisée : `GET https://api.open-meteo.com/v1/forecast?latitude=…&longitude=…&current=temperature_2m,wind_speed_10m,weather_code&timezone=auto`.
Délai maximal de 4 secondes : si la météo ne répond pas, la fiche s'affiche quand même, sans le bloc météo.

**3e API : Wikipédia en français (MediaWiki)** – <https://fr.wikipedia.org/w/api.php> – sans clé, contenu sous licence CC BY-SA.
Route utilisée : `GET /w/api.php?action=query&generator=geosearch&ggscoord=LAT|LON&ggsradius=10000&ggslimit=50&prop=pageimages|description&format=json&formatversion=2`.
Notre code Go classe les lieux par catégorie de loisir à partir de mots-clés dans leur nom (`loisirs.go`) et écarte le reste
(gares, hôpitaux, écoles…). Délai maximal de 5 secondes ; en cas d'échec, la section est simplement cachée.

Source des données : REST Countries (citée dans le pied de page). Drapeaux : `flags.restcountries.com`.

## 5. Scénario de test

| # | Requête | Situation | Résultat attendu | Résultat obtenu |
| --- | --- | --- | --- | --- |
| 1 | `GET /` | API disponible | 200, chiffres + graphique affichés | OK |
| 2 | `GET /catalogue` | Aucun paramètre | 200, 10 pays triés par nom, page 1 | OK |
| 3 | `GET /catalogue?q=DAKAR` | Recherche par capitale, en majuscules | 200, Sénégal | OK |
| 4 | `GET /catalogue?q=maroc` puis `?q=morocco` | Recherche en français puis en anglais | 200, Maroc dans les deux cas | OK |
| 5 | `GET /catalogue?region=Europe&pop_min=1000000&tri=pop_desc` | 2 filtres combinés + tri | 200, pays d'Europe ≥ 1 M hab., du plus peuplé au moins peuplé | OK |
| 6 | Lien « Suivant » en page 1 du test 5 (`par=10`) | Pagination | La page 2 garde `region`, `pop_min`, `tri` et `par` | OK |
| 7 | `GET /catalogue?q=zzzz` | **Cas sans résultat** | 200, message « Aucun résultat » | OK |
| 8 | `GET /catalogue?page=abc` | **Paramètre invalide** | 400, page d'erreur | OK |
| 9 | `GET /catalogue?par=15` | Taille de page non autorisée | 400 | OK |
| 10 | `GET /element?code=SEN` | Fiche | 200, fiche + voisins + même région | OK |
| 11 | `GET /element?code=XYZ` | Code inexistant | 404 | OK |
| 12 | `GET /nimporte-quoi` | **Adresse inconnue** | 404 | OK |
| 13 | `GET /` avec `RESTCOUNTRIES_URL=http://localhost:9` dans `.env` | **API coupée** | 502, page d'erreur propre, le serveur continue | OK |
| 14 | `.env` avec une fausse clé | Clé refusée (401) | 502 « Clé API refusée » | OK |
| 15 | POST `/favoris` (code `SEN`) puis `GET /favoris` | Niveau + | Senegal apparaît dans les favoris, `data/favoris.json` mis à jour | OK |
| 16 | `GET /element?code=ESP` | Deux API enchaînées | Bloc « Pour voyager » avec la météo à Madrid, +34, Euro (€), on roule à droite | OK |
| 17 | `GET /element?code=ESP` | Loisirs (3e API) | Section « Que faire à Madrid ? » : musées, monuments, nature, sorties | OK |

Ces cas sont aussi vérifiés automatiquement par `api_test.go` (fausse API avec 2 pages : 100 + 50 pays).

## 6. Qui a fait quoi, et usage de l'IA

| Membre | Travail |
| --- | --- |
| Basma | `api.go` (client, erreurs, délais), `api_test.go` |
| Mbayang | `main.go` (routes, erreurs, middlewares), `catalogue.go` (recherche, filtres, tri, pagination) |
| Sanna | `templates/`, `static/style.css`, `graphique.go`, page Favoris (`favoris.go`) |

Chaque membre a commité son propre travail : l'historique Git montre qui a fait quoi.

**Usage de l'IA :** l'IA (Claude) a été utilisée pour proposer une structure de projet, du code de départ, le design
et le scénario de test, puis pour corriger des bugs trouvés pendant nos essais.

**Ce que nous avons vérifié nous-mêmes :**

- le lancement depuis un clone propre, `go vet` et `go test` sans erreur ;
- chaque ligne du scénario de test, à la main, dans le navigateur ;
- la réponse réelle de l'API avec `curl` : nous avons constaté que la clé de démonstration ne renvoie qu'un seul pays
  (Canada), puis créé une vraie clé ;
- un bug de pagination trouvé en testant : seuls les 100 premiers pays étaient chargés, le Sénégal était introuvable.
  Corrigé en continuant à lire les pages jusqu'au total annoncé par l'API (254 pays) ;
- la recherche « Maroc » ne donnait rien car l'API renvoie les noms en anglais : ajout des noms français ;
- l'absence de clé dans le dépôt (`.env` dans `.gitignore`).
