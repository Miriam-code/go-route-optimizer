# go-route-optimizer / Route Club

Optimisation de tournées logistiques sur un réseau routier OpenStreetMap : Dijkstra et TSP en Go, avec une interface locale Route Club.

Les données cartographiques proviennent d’OpenStreetMap. Attribution : © les contributeurs OpenStreetMap, sous licence ODbL ; conserver cette attribution lors de toute redistribution des données ou de cartes dérivées.

## Prérequis et lancement

Go 1.22 ou ultérieur est requis. Depuis la racine du dépôt :

```sh
go run ./cmd/route-optimizer-web
```

Ouvrir [http://127.0.0.1:8080](http://127.0.0.1:8080). Le serveur Go sert l’interface et l’API sur la même adresse. Pour modifier le port, par exemple :

```sh
PORT=8090 go run ./cmd/route-optimizer-web
```

`WEB_DIR` permet de choisir le répertoire contenant les fichiers web ; sa valeur par défaut est `web`. Le serveur écoute sur `127.0.0.1` uniquement.

## Utiliser l’interface

1. Sélectionner un fichier OSM XML `.osm` (64 Mio maximum).
2. Entrer l’identifiant OSM du dépôt.
3. Entrer les identifiants OSM des points de livraison, séparés par des virgules, espaces ou retours à la ligne.
4. Choisir « Voisin », « 2-opt » ou « Or-opt », puis calculer la tournée.

Les identifiants doivent être des nœuds routiers importés dans le graphe ; un nœud OSM quelconque (par exemple un bâtiment, un feu ou un arrêt de bus hors chemin routier) ne suffit pas. Le dépôt et les clients doivent être distincts. La limite actuelle est de 200 points au total, dépôt inclus, donc 199 livraisons maximum.

Le bouton de démonstration charge `web/demo.osm`, avec le dépôt `101` et les livraisons `102`, `103`, `104` et `105`. Les chiffres affichés avant le clic sur « Calculer la tournée » sont un aperçu d’interface ; ils ne sont pas un résultat produit par Go. L’illustration de l’ordre des arrêts est schématique, pas une carte géographique. Le calcul réel démarre lorsque le formulaire est envoyé.

## Calcul effectué

L’importeur `internal/osm` accepte le format XML `.osm`, pas le format binaire PBF. Il conserve les routes carrossables reconnues, respecte les sens uniques pris en charge et pèse chaque segment par distance géodésique entre ses nœuds. Les restrictions de virage, tags conditionnels et règles d’accès spécifiques complexes ne sont pas modélisés.

Le flux de calcul est : import du graphe orienté, Dijkstra depuis chacun des points retenus pour remplir la matrice des distances, plus proche voisin pour produire une tournée fermée, puis éventuellement 2-opt ou Or-opt. Les améliorations sont des heuristiques locales et ne garantissent pas l’optimum global. La réponse donne l’ordre des points de livraison et leurs coordonnées ; elle ne fournit pas encore le chemin routier détaillé (nœuds intermédiaires) entre chaque arrêt.

## API locale

`GET /api/status` renvoie l’état du serveur :

```json
{"status":"ready"}
```

`POST /api/optimize` attend un formulaire `multipart/form-data` avec les champs :

| Champ | Valeur |
|---|---|
| `map` | Fichier OSM XML. |
| `depot` | Identifiant entier du nœud dépôt. |
| `stops` | Identifiants des clients, séparés par virgules, points-virgules, espaces ou retours ligne. |
| `improvement` | `none`, `2-opt` ou `or-opt`. |

Exemple :

```sh
curl -F 'map=@map.osm' \
  -F 'depot=2499743270' \
  -F 'stops=7223004840,14344657032' \
  -F 'improvement=2-opt' \
  http://127.0.0.1:8080/api/optimize
```

En cas de succès, la réponse JSON comprend `order` (dépôt en première et dernière position), `distanceMeters`, `algorithm` et `points` (identifiant, latitude et longitude pour chaque étape). Les erreurs d’entrée sont renvoyées en JSON sous la clé `error`.

## Organisation

| Chemin | Responsabilité |
|---|---|
| `cmd/route-optimizer-web` | Serveur HTTP et API de calcul. |
| `internal/graph` | Graphe orienté pondéré en liste d’adjacence. |
| `internal/osm` | Import OSM XML et conversion en graphe. |
| `internal/shortestpath` | Dijkstra, A* (heuristique à vol d’oiseau) et reconstruction des chemins. |
| `internal/distance` | Matrice de distances entre points choisis. |
| `internal/tsp` | Plus proche voisin, 2-opt et Or-opt. |
| `internal/vrp` | VRP capacitaire : Clarke & Wright (économies, version parallèle). |
| `internal/instance` | Génération reproductible de jeux de test et de réseaux en damier. |
| `cmd/gen-instances` | Ligne de commande de génération des jeux de test. |
| `internal/evaluation` | Banc d'essai : comparaisons, solution exacte de référence (Held-Karp), validation, export CSV. |
| `cmd/optimizer` | Ligne de commande `benchmark`. |
| `cmd/osm-extract` | Découpe d'un gros extrait OSM en carte routière d'une zone. |
| `data` | Cartes de Paris, réseaux synthétiques `.osm` et instances JSON générés. |
| `results` | Résultats du banc d'essai (CSV et métadonnées). |
| `web` | Interface Route Club, style, scripts et carte de démonstration. |
| `rapport-algorithmes.md` | Démarche, choix, complexités, tests et résultats mesurés. |

## A*, VRP et jeux de test

**A\*** (`shortestpath.AStar`) guide la recherche avec la distance à vol d'oiseau jusqu'à la cible. Il trouve la même distance que Dijkstra en explorant moins de nœuds (`Result.Expanded`). Comparaison : `go test ./internal/shortestpath -bench .`

**VRP** (`vrp.ClarkeWright`) part d'une tournée par client puis fusionne les tournées selon les plus grandes économies `s(i,j) = d(i,0) + d(0,j) − d(i,j)`, sans dépasser la capacité. À cause des sens uniques, on relie seulement la fin d'une tournée au début d'une autre. Les instances impossibles renvoient `ErrInfeasible`.

**Jeux de test** (`instance.Generate`) : clients tirés au hasard (graine fixe) parmi les nœuds accessibles depuis le dépôt et pouvant y revenir. Le dépôt par défaut est le nœud le plus proche du centre.

```sh
go run ./cmd/gen-instances grid -rows 25 -cols 25 -oneway 0.25 -seed 2 -out data/grid-25x25.osm
go run ./cmd/gen-instances instance -map data/grid-25x25.osm -customers 60 -vehicles 6 -seed 2 -out data/instances/grid-medium.json
```

| Instance | Carte | Clients | Véhicules | Capacité |
|---|---|---|---|---|
| `demo.json` | `web/demo.osm` | 4 | 2 | 10 |
| `grid-small.json` | `data/grid-10x10.osm` | 12 | 3 | 24 |
| `grid-medium.json` | `data/grid-25x25.osm` | 60 | 6 | 68 |
| `grid-tight.json` | `data/grid-25x25.osm` | 40 | 10 | 60 |

## Ligne de commande

`cmd/optimizer` propose les commandes de la spec (§7) : `route`, `tsp`, `vrp` et `benchmark` (voir « Banc d'essai »). `optimizer <commande> -h` liste les options.

Un point est soit un identifiant de nœud OSM, soit des coordonnées `lat,lon`. Les coordonnées sont rattachées au nœud routier le plus proche à vol d'oiseau (`distance.Snap`, parcours linéaire des nœuds en O(V)), et la distance de rattachement est affichée. Deux points rattachés au même nœud sont refusés.

```sh
# Plus court chemin (Dijkstra ou A*) : chemin, distance, statut, nœuds explorés, temps
go run ./cmd/optimizer route -map data/paris-medium.osm -from 48.8311,2.3557 -to 48.8337,2.3765 -algorithm astar

# TSP : plus proche voisin ou exact (Held-Karp, 16 clients max), amélioration facultative
go run ./cmd/optimizer tsp -map data/grid-10x10.osm -depot 56 -stops 1,10,91,100 -improve 2-opt+or-opt
go run ./cmd/optimizer tsp -map data/paris-medium.osm -depot 48.8311,2.3557 -stops "48.8337,2.3765; 48.8420,2.3655; 48.8270,2.3500"

# VRP capacitaire : clients "point:demande", Clarke & Wright, recherche locale facultative
go run ./cmd/optimizer vrp -map data/grid-10x10.osm -depot 56 -customers 1:4,10:4,91:4,100:4 -vehicles 2 -capacity 8
go run ./cmd/optimizer vrp -instance data/instances/grid-medium.json -improve local-search
```

| Option | Commandes | Valeurs |
|---|---|---|
| `-map` | toutes | Carte OSM XML. Avec `-instance`, la carte de l'instance est utilisée par défaut. |
| `-algorithm` | `route` | `dijkstra` ou `astar` (par défaut). |
| `-algorithm` | `tsp` | `nearest-neighbor` (par défaut) ou `exact`. |
| `-improve` | `tsp` | `none`, `2-opt`, `or-opt` ou `2-opt+or-opt`. |
| `-improve` | `vrp` | `none` ou `local-search` (2-opt puis Or-opt dans chaque tournée). |
| `-instance` | `tsp`, `vrp` | Fichier JSON de `cmd/gen-instances` (dépôt, clients, demandes, flotte, capacité). Les options explicites l'emportent. |
| `-vehicles`, `-capacity` | `vrp` | Taille de la flotte (0 = illimitée) et capacité de chaque véhicule. |
| `-json` | `route`, `tsp`, `vrp` | Sortie JSON au lieu du texte. |
| `-full-path` | `route` | Affiche tous les nœuds du chemin au lieu d'une version abrégée. |

Les identifiants de nœuds peuvent être séparés par des virgules. Les coordonnées, elles, se séparent par des `;`.

**Codes de sortie** : `0` succès ; `1` erreur (entrée invalide, nœud absent de la carte, fichier illisible) ; `2` entrée valide mais pas de solution. C'est le cas d'une destination inaccessible (par exemple à cause d'un sens unique), d'une tournée impossible ou d'un VRP irréalisable, avec la raison affichée (« 2 routes needed, 1 vehicles available »).

## Données

Les cartes réelles proviennent d'OpenStreetMap. © les contributeurs OpenStreetMap, données disponibles sous licence [ODbL](https://opendatacommons.org/licenses/odbl/).

**Sources** :

- `map.osm` : extrait OpenStreetMap du 13e arrondissement de Paris (environ 1,2 × 1,2 km, autour de la place d'Italie), exporté depuis [openstreetmap.org](https://www.openstreetmap.org/export).
- `Paris.osm.gz` : extrait BBBike de Paris (OSM XML compressé, environ 470 Mo, 18 millions de nœuds), téléchargé le 30/11/2026 depuis [download.bbbike.org/osm/bbbike/Paris](https://download.bbbike.org/osm/bbbike/Paris/).

Ces deux fichiers sont trop gros pour GitHub et ne sont pas versionnés (voir `.gitignore`) : seules les cartes découpées le sont.

**Cartes découpées** : `cmd/osm-extract` lit la source en flux (le `.gz` n'a pas besoin d'être décompressé). Il ne garde que les routes carrossables (même filtre que l'importeur) situées dans une zone, et coupe les routes qui sortent de la zone pour que chaque nœud référencé existe. La zone est donnée dans l'ordre sud,ouest,nord,est. Les trois zones sont centrées sur le 13e arrondissement et emboîtées : la moyenne est découpée dans la grande, ce qui donne le même résultat qu'un découpage dans `Paris.osm.gz` sans relire les 470 Mo.

```sh
go run ./cmd/osm-extract -in map.osm             -bbox 48.8247,2.3480,48.8356,2.3641 -out data/paris-small.osm
go run ./cmd/osm-extract -in data/Paris.osm.gz   -bbox 48.790,2.296,48.870,2.416     -out data/paris-large.osm
go run ./cmd/osm-extract -in data/paris-large.osm -bbox 48.812,2.329,48.848,2.383    -out data/paris-medium.osm
```

| Carte | Zone | Nœuds | Arcs | Taille |
|---|---|---|---|---|
| `paris-small.osm` | Place d'Italie et Butte-aux-Cailles, environ 1,2 × 1,2 km | 1 445 | 2 172 | 305 Ko |
| `paris-medium.osm` | 13e arrondissement et ses abords, environ 4,0 × 4,0 km | 15 075 | 22 670 | 3,5 Mo |
| `paris-large.osm` | Sud et centre-est de Paris, proche banlieue (Gentilly, Ivry), environ 8,9 × 8,8 km | 68 735 | 104 462 | 14 Mo |

**Limites connues** : le découpage rectangulaire coupe des rues au bord de la zone et crée des impasses, parfois à sens unique. Certaines paires de nœuds n'ont donc pas de chemin (10 paires sur 50 sur la petite et la moyenne carte, 5 sur la grande, dans le banc d'essai). Le dépôt des instances est donc choisi parmi les nœuds reliés, dans les deux sens, à au moins la moitié de la carte. Les restrictions de virage et les tags conditionnels ne sont pas modélisés.

## Banc d'essai

```sh
go run ./cmd/optimizer benchmark -maps data/paris-small.osm,data/paris-medium.osm,data/paris-large.osm -out results
```

La commande compare, sur chaque carte :

- **Dijkstra et A\*** sur les mêmes paires origine-destination tirées au hasard (`-pairs`, 50 par défaut). Les deux s'arrêtent à la cible (`shortestpath.DijkstraTo` et `AStar`) et comptent les nœuds explorés.
- **Le TSP** : plus proche voisin seul, puis suivi de 2-opt, d'Or-opt, ou des deux, pour plusieurs nombres de clients (`-clients`). Jusqu'à `-exact-limit` clients (12 par défaut), l'optimum est calculé par Held-Karp et sert de référence. Au-delà, la référence est la meilleure tournée observée, qui n'est pas forcément optimale.
- **Le VRP** : Clarke & Wright avec et sans 2-opt/Or-opt dans chaque tournée, pour plusieurs tailles de flotte (`-vehicles`). La capacité vaut `ceil(1,25 × demande totale / véhicules)`.

Chaque temps est la médiane de `-repeats` exécutions (5 par défaut). Les résultats de `results/` ont été obtenus avec `-repeats 9`, puis chaque temps a été remplacé par la médiane de 5 campagnes complètes, car la machine était très chargée (voir `metadata.txt`). Toutes les solutions sont revérifiées indépendamment (clients servis une fois, capacités, distances recalculées). La graine `-seed` fixe les paires, les clients et les demandes : les résultats sont reproductibles.

Fichiers produits dans `results/` (distances en mètres, temps en microsecondes) :

| Fichier | Contenu |
|---|---|
| `maps.csv` | Taille de chaque carte et temps d'import. |
| `instances.csv` | Instances générées, temps de calcul de la matrice, paires inaccessibles. |
| `shortest_paths.csv` | Une ligne par paire et par algorithme : distance, nœuds explorés, temps. |
| `tsp.csv` | Une ligne par instance et par méthode : distance, référence, écart en %, temps, validité. |
| `vrp.csv` | Une ligne par configuration et par méthode : distance, véhicules utilisés, charge maximale, réalisabilité, temps. |
| `metadata.txt` | Date, version de Go, machine, paramètres, définition de la référence. |

## Tests

Exécuter toute la suite depuis la racine :

```sh
go test ./...
```

Les tests couvrent graphe orienté, poids invalides, Dijkstra, A* (égalité avec Dijkstra sur grilles aléatoires), distances inaccessibles, matrice, import OSM, heuristiques TSP, VRP Clarke & Wright (capacité, asymétrie, instances irréalisables), génération des jeux de test et endpoint HTTP avec la carte de démonstration. Aucun paquet externe n’est nécessaire.