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
| `data` | Réseaux synthétiques `.osm` et instances JSON générés. |
| `web` | Interface Route Club, style, scripts et carte de démonstration. |
| `rapport-algorithmes.md` | Démarche, choix, complexités, tests et résultats mesurés. |

## A*, VRP et jeux de test

**A\*** (`shortestpath.AStar`) utilise la distance haversine entre les coordonnées OSM du nœud courant et de la cible. Les arêtes importées étant pondérées par cette même distance (même rayon terrestre), l’heuristique est admissible et cohérente : A* renvoie la même distance que Dijkstra en explorant moins de nœuds. `Result.Expanded` permet de comparer le nombre de nœuds traités ; `go test ./internal/shortestpath -bench .` compare les temps sur des requêtes aléatoires identiques.

**VRP** (`vrp.ClarkeWright`) part d’une tournée dépôt → client → dépôt par client, puis fusionne les tournées par économies décroissantes `s(i,j) = d(i,0) + d(0,j) − d(i,j)` tant que la capacité est respectée. Les distances pouvant être asymétriques (sens uniques), une fusion relie toujours la fin d’une tournée au début d’une autre, sans inversion. Sont signalés : demande supérieure à la capacité, client inaccessible depuis ou vers le dépôt, demande totale impossible à servir avec la flotte (`ErrInfeasible`), et heuristique ayant produit plus de tournées que de véhicules (`ErrTooManyRoutes`).

**Jeux de test** : `instance.Generate` tire, avec une graine fixe, des clients parmi les nœuds atteignables depuis le dépôt et pouvant y revenir, avec des demandes aléatoires. Par défaut, le dépôt est le nœud le plus proche du barycentre et la capacité laisse environ 25 % de marge.

```sh
go run ./cmd/gen-instances grid -rows 25 -cols 25 -oneway 0.25 -jitter 0.3 -seed 2 -out data/grid-25x25.osm
go run ./cmd/gen-instances instance -map data/grid-25x25.osm -customers 60 -vehicles 6 -seed 2 -name grid-medium -out data/instances/grid-medium.json
```

| Instance | Carte | Clients | Véhicules | Capacité |
|---|---|---|---|---|
| `demo.json` | `web/demo.osm` | 4 | 2 | 10 |
| `grid-small.json` | `data/grid-10x10.osm` | 12 | 3 | auto (24) |
| `grid-medium.json` | `data/grid-25x25.osm` | 60 | 6 | auto (68) |
| `grid-tight.json` | `data/grid-25x25.osm` | 40 | 10 | 60 (marge faible) |

## Tests

Exécuter toute la suite depuis la racine :

```sh
go test ./...
```

Les tests couvrent graphe orienté, poids invalides, Dijkstra, A* (égalité avec Dijkstra sur grilles aléatoires), distances inaccessibles, matrice, import OSM, heuristiques TSP, VRP Clarke & Wright (capacité, asymétrie, instances irréalisables), génération des jeux de test et endpoint HTTP avec la carte de démonstration. Aucun paquet externe n’est nécessaire.