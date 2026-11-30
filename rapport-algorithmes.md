# Rapport technique : routage et optimisation de tournées

## Périmètre

Le projet comprend :

- un importeur OSM XML et un graphe routier orienté ;
- Dijkstra et A* pour le plus court chemin ;
- la matrice de distances et le rattachement de coordonnées GPS au réseau ;
- pour le TSP : le plus proche voisin, les améliorations 2-opt et Or-opt, et une résolution exacte (Held-Karp) qui sert de référence ;
- pour le VRP capacitaire : Clarke & Wright, avec une recherche locale facultative dans chaque tournée ;
- une ligne de commande (`route`, `tsp`, `vrp`, `benchmark`) et une interface web locale, Route Club ;
- un banc d'essai reproductible sur trois cartes réelles de Paris.

Ne sont pas inclus : l'import PBF, les restrictions de virage, les fenêtres horaires, et le chemin routier détaillé dans la réponse de l'API web.

## Démarche d'implémentation

1. Définir un modèle de graphe avec liste d'adjacence. Chaque arête est dirigée ; un sens aller-retour nécessite donc deux arêtes explicites. Cela permet de représenter les sens uniques sans logique particulière dans Dijkstra.
2. Valider à l'ajout que les extrémités existent et que le poids est fini et non négatif. Ces invariants sont nécessaires au bon fonctionnement de Dijkstra.
3. Implémenter Dijkstra avec un tas binaire de la bibliothèque standard `container/heap`. L'algorithme renvoie un arbre des plus courts chemins depuis une origine, incluant les distances atteignables et les prédécesseurs pour reconstruire les itinéraires.
4. Construire la matrice en lançant Dijkstra une fois pour chaque point retenu (dépôt et clients), puis en ne recopiant que les distances vers les autres points retenus.
5. Construire une tournée gloutonne : partir du dépôt, choisir parmi les clients non visités celui dont la distance dirigée depuis le point courant est minimale, puis vérifier le retour au dépôt.
6. Importer les nœuds et chemins XML, filtrer les voies routières prévues pour un véhicule standard, puis générer un ou deux arcs selon les sens de circulation.
7. Ajouter 2-opt et Or-opt comme améliorations répétées de la tournée. Chaque candidate est évaluée à partir de la matrice dirigée ; les améliorations cessent quand une passe complète ne trouve plus de solution moins coûteuse.
8. Ajouter des tests sur des graphes et matrices construits en mémoire afin de contrôler les coûts connus, les arcs orientés, les distances inaccessibles et la validité des tournées.
9. Ajouter A*, guidé par la distance à vol d'oiseau, et une version de Dijkstra qui s'arrête à la cible, pour comparer les deux algorithmes dans les mêmes conditions.
10. Ajouter le VRP capacitaire par Clarke & Wright, et un générateur reproductible de jeux de test (dépôt, clients, demandes).
11. Ajouter une résolution exacte du TSP (Held-Karp) pour mesurer l'écart des heuristiques à l'optimum, et des vérifications de validité indépendantes du code des algorithmes.
12. Construire le banc d'essai : mêmes requêtes pour chaque algorithme, temps médians, export CSV et métadonnées. C'est en l'utilisant qu'un défaut d'évaluation dans 2-opt a été détecté et corrigé (voir « Recherche locale »).
13. Découper trois cartes réelles de Paris de tailles croissantes et y lancer la campagne de mesures.

## Choix d'implémentation

### Graphe

Le graphe est représenté par une table des nœuds et une table d'adjacence indexée par identifiant. Pour `V` sommets et `E` arêtes, l'espace occupé est `O(V + E)` ; l'accès à la liste des voisins est proportionnel au degré sortant. Cette représentation est adaptée aux réseaux routiers, qui sont généralement clairsemés.

Les poids sont des `float64`, ce qui permet de conserver des longueurs exprimées en mètres avec une précision suffisante pour les données routières usuelles. Le graphe ne dépend pas d'OSM : c'est l'importeur qui crée les nœuds et les arcs après avoir interprété les tags des routes.

### Import OSM XML

Le package `internal/osm` accepte un document XML via un lecteur ou un fichier `.osm`. Il collecte les coordonnées des nœuds et les références des chemins routiers, puis construit le graphe. Les segments sont pondérés par la distance haversine entre leurs coordonnées, avec un rayon terrestre moyen de `6 371 008,8 m`.

Une liste blanche de valeurs `highway` conserve les principales catégories routières (motorway à tertiary et leurs bretelles, unclassified, residential, living_street, service et road). Les voies explicitement `access=no/private`, `vehicle=no/private`, `motor_vehicle=no/private` ou `motorcar=no/private` sont écartées. `oneway=yes/true/1` crée un arc dans l'ordre des références, `oneway=-1` dans l'ordre inverse, et les autres valeurs prises en charge créent deux arcs ; un rond-point est à sens unique par défaut sauf si `oneway=no` est explicite.

Le format PBF, les tags conditionnels, les exceptions de sens uniques, les restrictions de virage et certaines règles d'accès propres à chaque pays ne sont pas interprétés. Un chemin routier faisant référence à un nœud absent provoque une erreur, plutôt qu'une importation silencieusement partielle. Pour `B` octets XML, `P` nœuds, `R` références dans les chemins conservés, `V` sommets routiers et `E` arcs produits, le temps de lecture/construction est `O(B + P + R + E)`. La mémoire utilisée est `O(P + R + V + E)` car les coordonnées XML et les chemins retenus sont conservés avant la construction finale du graphe.

### Dijkstra

Le tas binaire permet de sélectionner le sommet ayant la plus petite distance provisoire. Cette version insère une nouvelle entrée lors d'une amélioration et ignore les anciennes entrées lorsqu'elles ressortent du tas. Sa borne est `O((V + E) log(E + 1))` et son espace auxiliaire peut atteindre `O(E)` hors graphe. Pour un graphe simple, où `E` est borné par `V²`, le facteur logarithmique s'écrit aussi `O(log V)` et on retrouve la borne usuelle `O((V + E) log V)`. Une variante avec tas indexé et diminution de clé aurait une borne `O((V + E) log V)` et un espace auxiliaire `O(V)`.

L'implémentation calcule toutes les distances atteignables depuis une origine, ce qui convient à la construction de la matrice. Une destination inaccessible n'est pas associée à une distance numérique sentinelle : elle est simplement absente des résultats et `PathTo` renvoie un indicateur `reachable=false`.

Pour une requête d'un point à un autre, `DijkstraTo` s'arrête dès que la cible sort du tas et compte les nœuds explorés. Elle renvoie le même type de résultat qu'A* (`Result` : chemin, distance, `Found`, `Expanded`). La comparaison entre les deux algorithmes porte donc uniquement sur l'heuristique : arrêt anticipé, tas et structures sont identiques.

### A*

A* (`shortestpath.AStar`) extrait du tas le nœud qui minimise `f(n) = g(n) + h(n)`. Ici, `g(n)` est la distance déjà parcourue depuis l'origine, et `h(n)` est la distance haversine à vol d'oiseau entre `n` et la cible, calculée avec le même rayon terrestre que l'importeur.

Cette heuristique est **admissible**. Le poids d'un arc est la distance haversine entre ses deux extrémités, et la distance sur la sphère respecte l'inégalité triangulaire. Un chemin routier est donc toujours au moins aussi long que la ligne droite entre ses extrémités : `h(n) ≤ h*(n)`, où `h*(n)` est le vrai coût restant.

Pour la même raison, elle est **cohérente** : pour tout arc `(m, n)`, on a `h(m) ≤ c(m, n) + h(n)`. Une conséquence pratique : un nœud n'est développé qu'une fois. L'implémentation ignore simplement les entrées obsolètes du tas, comme Dijkstra, sans ensemble fermé séparé.

Dans le pire cas, la complexité reste celle de Dijkstra, `O((V + E) log V)`. Si `h = 0`, A* devient exactement Dijkstra. Le gain dépend de la qualité de l'heuristique et de la géométrie du réseau (voir « Résultats »). Le test `TestDijkstraToMatchesTreeAndAStar` vérifie sur des grilles aléatoires que les deux algorithmes donnent la même distance et qu'A* n'explore jamais plus de nœuds que Dijkstra.

### Matrice de distances

Pour `N` points de livraison, dépôt inclus, la matrice comporte `N × N` cases. Elle exécute une fois Dijkstra depuis chaque point ; le coût est donc `O(N (V + E) log(E + 1))` avec cette implémentation. Le stockage de la matrice est `O(N²)`. Les distances peuvent être asymétriques, notamment en présence de sens uniques, et les paires inaccessibles sont distinguées d'une distance nulle par un booléen de disponibilité.

Cette version réutilise le résultat d'une exécution de Dijkstra pour toutes les destinations d'une même origine. Elle ne met pas encore en cache les résultats entre des appels distincts à `Compute`.

### Rattachement des points au réseau

Un point peut être donné par son identifiant de nœud OSM, ou par des coordonnées `lat,lon`. Dans le second cas, `distance.Snap` le rattache au nœud du graphe le plus proche à vol d'oiseau (distance haversine). En cas d'égalité, le plus petit identifiant est retenu, pour que le résultat soit déterministe.

Tous les nœuds du graphe appartiennent à une route carrossable, puisque l'import ne garde qu'eux : un point est donc toujours rattaché à une route. La distance de rattachement est renvoyée et affichée, ce qui permet de repérer un point très éloigné du réseau.

La recherche est un parcours linéaire des nœuds, en `O(V)` par point. Elle prend environ 3 ms par point sur la grande carte (66 482 nœuds, médiane de 21 mesures), ce qui suffit pour quelques dizaines de points. Pour des milliers de points, un index spatial (grille ou k-d tree) serait nécessaire.

Enfin, deux points rattachés au même nœud sont refusés, avec un message explicite. Sinon, un client serait compté deux fois.

### TSP par plus proche voisin

La tournée est construite en recherchant, à chaque étape, le client non visité au coût minimal depuis le point courant. La recherche linéaire du prochain client est répétée jusqu'à la visite des `N - 1` clients, soit `O(N²)` temps et `O(N)` espace pour l'ordre et l'ensemble des visites. Le retour au dépôt est ensuite ajouté et doit être atteignable.

Cette heuristique est simple à expliquer et rapide, mais elle ne garantit pas une tournée optimale. Avec des distances dirigées, la sélection utilise toujours le coût dans le sens réellement parcouru ; aucune symétrie n'est supposée. La méthode peut échouer à construire une tournée complète, même si d'autres ordres de visite pourraient exister : ce comportement est signalé explicitement plutôt que de retourner une tournée incomplète.

### Interface web et API

Le serveur `cmd/route-optimizer-web` sert les fichiers de `web/` et expose `GET /api/status` ainsi que `POST /api/optimize`. La requête de calcul est un formulaire multipart contenant le fichier `.osm`, un identifiant de dépôt, une liste d'identifiants de clients et une option d'amélioration. Le serveur limite l'upload à 64 Mio et la tournée à 200 points au total, dépôt inclus (199 livraisons). Il écoute par défaut sur `127.0.0.1:8080`, configurable par `PORT`, et n'est donc pas exposé sur le réseau.

L'interface affiche les métriques et l'ordre des arrêts. Le dessin du parcours est un schéma d'ordre non géographique ; l'API retourne les coordonnées des points d'arrêt, mais pas les nœuds intermédiaires de chaque plus court chemin. Le bouton de démonstration remplit l'interface et charge `web/demo.osm`; ses métriques initiales sont un aperçu illustratif jusqu'à l'envoi du formulaire au backend.

Les données de la carte réelle utilisée lors des essais sont issues d'OpenStreetMap. Pour toute redistribution des données ou cartes dérivées, conserver l'attribution OpenStreetMap et respecter la licence ODbL indiquée dans le fichier source.

### Recherche locale : 2-opt et Or-opt

Les deux fonctions reçoivent une tournée fermée et recalculent son coût depuis la matrice ; elles ne font donc pas confiance à la distance éventuellement fournie par l'appelant. Elles renvoient une nouvelle tournée et ne modifient pas la valeur passée en entrée.

2-opt remplace deux arcs non adjacents et inverse l'ordre des clients entre ces arcs. Avec des coûts asymétriques, l'inversion change aussi chaque arc interne du segment : le coût d'un mouvement vaut

`Δ = c(a, c) + c(b, d) − c(a, b) − c(c, d) + (coût interne dans le sens inverse) − (coût interne dans le sens initial)`.

L'implémentation refuse un mouvement si l'un des arcs requis est inaccessible. Deux tableaux de sommes préfixes, l'un dans le sens parcouru et l'autre dans le sens inverse, rendent l'évaluation de chaque échange constante : `O(N²)` temps par passe et `O(N)` espace auxiliaire.

**Correction apportée.** La première version ajoutait le coût interne inversé, mais ne retirait pas le coût interne initial. Presque tous les mouvements paraissaient donc plus chers qu'ils ne l'étaient, et 2-opt ne modifiait quasiment jamais la tournée. Le banc d'essai l'a révélé : sur les grilles, `nn+2-opt` donnait exactement la même distance que le plus proche voisin sur toutes les instances.

Deux tests de non-régression ont été ajoutés. Le premier vérifie le décroisement d'une tournée symétrique. Le second vérifie, sur 40 matrices aléatoires symétriques et asymétriques, qu'après 2-opt aucune inversion ne réduit plus le coût, en recalculant les coûts entièrement. Les deux échouent sur l'ancienne version et passent sur la nouvelle.

Or-opt retire une chaîne contiguë de un, deux ou trois clients et la réinsère après une autre position, sans inverser son ordre. Le coût d'un déplacement ne change que les arcs autour de la chaîne et de sa nouvelle position ; chaque candidat est donc évalué en temps constant. Comme la longueur des chaînes est plafonnée à trois, une passe coûte `O(N²)` temps et l'algorithme utilise `O(N)` espace pour les tournées candidates.

Les deux méthodes choisissent la meilleure amélioration trouvée à chaque passe et s'arrêtent à un optimum local. Le nombre de passes dépend des données et n'est pas borné par un paramètre dans cette première API ; la qualité finale dépend du circuit initial et aucune optimalité globale n'est garantie.

### TSP exact : Held-Karp

Pour mesurer l'écart des heuristiques à l'optimum, et pas seulement à la meilleure solution observée, `evaluation.ExactTSP` résout le TSP par programmation dynamique (Held et Karp, 1962). On note `best[S][j]` le coût minimal pour partir du dépôt, visiter exactement l'ensemble de clients `S` et finir sur le client `j`. Il se calcule par :

`best[S ∪ {k}][k] = min sur j ∈ S de best[S][j] + c(j, k)`.

L'optimum est ensuite `min sur j de best[tous][j] + c(j, dépôt)`. La méthode accepte les distances asymétriques et les paires inaccessibles. Elle coûte `O(2ⁿ · n²)` en temps et `O(2ⁿ · n)` en mémoire, pour `n` clients ; elle est limitée à 16 clients. Elle est testée contre une énumération exhaustive des permutations sur 20 matrices aléatoires.

### VRP capacitaire : Clarke & Wright

`vrp.ClarkeWright` part d'une tournée aller-retour par client. Il calcule les économies `s(i, j) = c(i, 0) + c(0, j) − c(i, j)` et les trie par ordre décroissant. Il fusionne ensuite deux tournées quand `i` termine l'une, que `j` commence l'autre, et que la charge cumulée ne dépasse pas la capacité. Comme les distances sont dirigées, seule la fin d'une tournée est reliée au début d'une autre, sans inversion.

Avec `N` clients, le calcul et le tri des économies coûtent `O(N² log N)`. Les fusions coûtent `O(N²)` dans le pire cas, à cause de la mise à jour de l'appartenance des clients.

L'heuristique ne contrôle pas le nombre de tournées. Si elle en produit plus que de véhicules disponibles, l'instance est signalée comme irréalisable (`ErrInfeasible`), même si un autre regroupement aurait pu suffire (voir « Résultats »).

**Variante avec recherche locale.** `evaluation.ImproveRoutes` applique 2-opt puis Or-opt à l'intérieur de chaque tournée, sur la sous-matrice de ses points. Les clients ne changent pas de véhicule, donc les charges restent valides. Le coût s'ajoute à celui de Clarke & Wright, en `O(Σ nₖ²)` par passe, où `nₖ` est le nombre de clients de la tournée `k`.

### Validation indépendante

Le banc d'essai et la ligne de commande ne font pas confiance aux distances annoncées par les algorithmes. `CheckTour` et `CheckVRP` recalculent chaque distance depuis la matrice et vérifient que :

- chaque tournée part du dépôt et y revient ;
- chaque client est servi exactement une fois ;
- les charges sont exactes et respectent la capacité ;
- le nombre de véhicules utilisés ne dépasse pas la flotte.

### Ligne de commande

`cmd/optimizer` expose `route` (Dijkstra ou A*), `tsp` (plus proche voisin ou exact, avec amélioration facultative), `vrp` (Clarke & Wright, avec recherche locale facultative) et `benchmark`. Les sorties suivent le §8.2 de la spec, en texte ou en JSON. Par exemple, `tsp` donne la distance avant et après amélioration, et `vrp` donne la charge de chaque véhicule.

Le code de sortie distingue trois cas : `0` succès, `1` entrée invalide, `2` entrée valide mais sans solution (destination inaccessible, tournée impossible ou VRP irréalisable).

## Complexités des implémentations

`V` est le nombre de sommets, `E` le nombre d'arcs, `N` le nombre de points (dépôt inclus) et `n = N − 1` le nombre de clients.

| Algorithme | Temps | Mémoire auxiliaire | Remarque |
|---|---|---|---|
| Import OSM XML | `O(B + P + R + E)` | `O(P + R + V + E)` | `B` octets, `P` nœuds lus, `R` références conservées. |
| Dijkstra (tas binaire, entrées obsolètes ignorées) | `O((V + E) log V)` | `O(E)` | `DijkstraTo` s'arrête à la cible ; même borne dans le pire cas. |
| A* (haversine) | `O((V + E) log V)` au pire | `O(E)` | Nombre de nœuds explorés réduit en pratique, d'autant plus que la cible est loin. |
| Matrice de distances | `O(N (V + E) log V)` | `O(N²)` | Un Dijkstra complet par point. |
| Rattachement GPS | `O(V)` par point | `O(1)` | Parcours linéaire. |
| Plus proche voisin | `O(N²)` | `O(N)` | Recherche linéaire du prochain client. |
| 2-opt | `O(N²)` par passe | `O(N)` | Évaluation en `O(1)` grâce aux sommes préfixes. |
| Or-opt (chaînes de 1 à 3) | `O(N²)` par passe | `O(N)` | Évaluation en `O(1)`, sans inversion. |
| Held-Karp | `O(2ⁿ · n²)` | `O(2ⁿ · n)` | Exact, limité à 16 clients. |
| Clarke & Wright | `O(N² log N)` | `O(N²)` | Tri des économies. |

Le nombre de passes des recherches locales n'est pas borné a priori : il dépend du circuit initial et des données.

## Protocole expérimental

- **Données** : trois cartes routières de Paris de tailles croissantes, centrées sur le 13e arrondissement. La petite vient de notre export `map.osm` d'OpenStreetMap ; la moyenne et la grande sont découpées avec `cmd/osm-extract` dans l'extrait BBBike de Paris (téléchargé le 30/11/2026). La méthode et les zones sont décrites dans la section « Données » du README.

| Carte | Zone | Nœuds | Arcs | Import |
|---|---|---|---|---|
| `paris-small.osm` | Place d'Italie et Butte-aux-Cailles, environ 1,2 × 1,2 km | 1 445 | 2 172 | 29 ms |
| `paris-medium.osm` | 13e arrondissement et ses abords, environ 4,0 × 4,0 km | 15 075 | 22 670 | 864 ms |
| `paris-large.osm` | Sud et centre-est de Paris, environ 8,9 × 8,8 km | 68 735 | 104 462 | 2 993 ms |

- **Plus court chemin** : 50 paires origine-destination tirées au hasard par carte, identiques pour Dijkstra et A*.
- **TSP et VRP** : instances de 5, 8, 10, 12, 20 et 50 clients par carte. Le dépôt est le nœud le plus proche du centre parmi ceux qui sont reliés, dans les deux sens, à au moins la moitié de la carte : sur la grande carte, le nœud le plus proche du centre était dans un petit morceau de réseau isolé. Les clients sont tirés parmi les nœuds accessibles depuis le dépôt et pouvant y revenir. Les demandes sont entières, entre 1 et 10.
- **Flottes VRP** : 2, 3 et 5 véhicules. La capacité vaut `ceil(1,25 × demande totale / véhicules)`, et au moins la plus grosse demande.
- **Référence pour l'écart** : jusqu'à 12 clients, l'optimum exact calculé par Held-Karp. Au-delà, la meilleure tournée observée parmi les heuristiques, qui n'est pas forcément optimale. L'écart vaut `(distance − référence) / référence × 100`.
- **Temps** : médiane de 9 exécutions pour chaque mesure. La machine était très chargée pendant les mesures (mémoire saturée), et les temps variaient jusqu'à ×3 d'une campagne à l'autre. Nous avons donc lancé 5 campagnes complètes et gardé, pour chaque temps, la médiane des 5. Les distances sont identiques d'une campagne à l'autre. **Les temps absolus sont gonflés** : il faut surtout lire les rapports entre méthodes et l'évolution avec la taille.
- **Reproductibilité** : graine 1. Commande : `go run ./cmd/optimizer benchmark -repeats 9 -maps data/paris-small.osm,data/paris-medium.osm,data/paris-large.osm -out results`.
- **Machine** : macOS, Intel Core i5-1038NG7 (4 cœurs, 8 threads), 16 Go de mémoire, Go 1.24.0.

Les résultats bruts sont dans `results/` (`shortest_paths.csv`, `tsp.csv`, `vrp.csv`, `instances.csv`, `maps.csv`, `metadata.txt`).

## Résultats

### Dijkstra contre A*

Les valeurs sont des médianes sur les paires pour lesquelles un chemin existe. Le rapport « Dijkstra / A* » est calculé paire par paire, puis on en prend la médiane.

| Carte | Paires avec chemin | Distance médiane | Nœuds explorés (Dijkstra → A*) | Rapport | Temps (Dijkstra → A*) | Rapport |
|---|---|---|---|---|---|---|
| Petite | 40 / 50 | 1,0 km | 699 → 212 | ×2,9 | 0,31 → 0,14 ms | ×1,8 |
| Moyenne | 40 / 50 | 2,5 km | 5 148 → 804 | ×5,4 | 3,79 → 0,69 ms | ×4,3 |
| Grande | 45 / 50 | 5,5 km | 35 018 → 4 703 | ×5,5 | 70,0 → 6,5 ms | ×7,5 |

Les deux algorithmes trouvent la même distance sur toutes les paires : le banc d'essai renvoie une erreur s'ils divergent. A* n'explore jamais plus de nœuds que Dijkstra.

Selon les paires, le rapport du nombre de nœuds explorés varie entre ×1,2 et ×26. A* est **plus lent** que Dijkstra sur 2 des 40 paires de la petite carte, et sur aucune paire des deux autres cartes.

Quand la cible est **inaccessible**, A* explore exactement autant de nœuds que Dijkstra : toute la partie du graphe accessible depuis l'origine. Sur la grande carte, cela représente 65 800 nœuds (médiane). Sur la petite et la moyenne carte, les origines concernées sont dans de petits morceaux coupés par le bord de la carte (4 et 14 nœuds explorés).

### TSP : écart et temps

Écart à l'optimum (Held-Karp) sur les 12 instances de 5 à 12 clients (4 tailles × 3 cartes) :

| Méthode | Écart moyen | Écart maximal |
|---|---|---|
| Plus proche voisin | 14,6 % | 32,5 % |
| + 2-opt | 5,6 % | 17,7 % |
| + Or-opt | 1,3 % | 6,2 % |
| + 2-opt puis Or-opt | 0,8 % | 6,2 % |

Instances de 50 clients : écart à la meilleure tournée observée, et temps médian.

| Méthode | Petite | Moyenne | Grande |
|---|---|---|---|
| Plus proche voisin | 22,5 % · 0,07 ms | 19,6 % · 0,07 ms | 25,6 % · 0,08 ms |
| + 2-opt | 16,6 % · 0,27 ms | 12,4 % · 0,86 ms | 20,1 % · 1,42 ms |
| + Or-opt | 0 % · 8,3 ms | 0 % · 15,2 ms | 0 % · 12,3 ms |
| + 2-opt puis Or-opt | 0 % · 8,1 ms | 0 % · 9,6 ms | 0 % · 6,3 ms |

Temps de Held-Karp (sur les trois cartes) : 0,004 ms pour 5 clients, 0,07 à 0,12 ms pour 8, 0,52 à 0,56 ms pour 10, et 2,7 à 5,1 ms pour 12.

### VRP : Clarke & Wright

| Carte, 50 clients | Véhicules | Capacité | Distance C&W | Économie / allers-retours | Avec recherche locale | Gain |
|---|---|---|---|---|---|---|
| Petite | 2 | 173 | 15,0 km | 76,5 % | 13,9 km | 7,9 % |
| Petite | 5 | 69 | 16,4 km | 74,4 % | 15,5 km | 5,1 % |
| Moyenne | 2 | 171 | 41,7 km | 81,1 % | 40,3 km | 3,3 % |
| Moyenne | 5 | 69 | 50,6 km | 77,0 % | 49,2 km | 2,7 % |
| Grande | 2 | 170 | 83,3 km | 80,9 % | 79,0 km | 5,2 % |
| Grande | 5 | 68 | 96,8 km | 77,8 % | 93,7 km | 3,2 % |

Sur les 54 configurations (3 cartes × 6 tailles × 3 flottes), voici ce qu'apporte la recherche locale :
- gain moyen de 1,1 %, et jusqu'à 7,9 % ;
- aucun gain dans 33 cas, tous avec des tournées courtes (1 à 6 clients en moyenne) que Clarke & Wright ordonne déjà bien ;
- temps total multiplié par 1,2 à 3,4 (par exemple 0,94 → 1,89 ms sur la grande carte avec 50 clients et 2 véhicules).

**Configurations irréalisables** : dans 7 des 54 configurations, Clarke & Wright construit une tournée de plus que le nombre de véhicules disponibles, alors que la capacité totale dépasse la demande de 25 %. Par exemple, sur la grande carte avec 50 clients et 3 véhicules de capacité 113 (demande de 271), il construit 4 tournées. Les autres cas : petite carte avec 8, 10 et 12 clients (2 véhicules), 10 clients (3 véhicules) et 50 clients (3 véhicules) ; moyenne carte avec 8 clients et 5 véhicules. Ces instances sont signalées comme irréalisables.

### Coût de la matrice de distances

| Carte | 5 clients | 12 clients | 50 clients |
|---|---|---|---|
| Petite | 6 ms | 8 ms | 42 ms |
| Moyenne | 108 ms | 388 ms | 1 282 ms |
| Grande | 1 060 ms | 2 901 ms | 8 080 ms |

Le temps croît à peu près linéairement avec le nombre de points : un Dijkstra complet par point, soit environ 150 à 220 ms par point sur la grande carte. Il croît aussi avec la taille du graphe.

## Analyse : compromis entre qualité et temps

**A\* rapporte davantage sur les grands graphes.** Dijkstra explore un « disque » de nœuds autour de l'origine, jusqu'à atteindre la cible. A* oriente sa recherche vers la cible. D'une carte à l'autre, le gain augmente avec la taille du graphe : ×2,9 de nœuds en moins sur la petite carte, ×5,5 sur la grande.

En revanche, **sur une même carte**, le gain diminue quand le trajet s'allonge (corrélation de rang de Spearman entre la distance et le rapport : −0,51 sur la petite carte, −0,36 sur la moyenne, −0,45 sur la grande). Sur la petite et la moyenne carte, les paires où A* gagne le moins (×1,2 et ×2,0) sont parmi les plus longues ; sur la grande, la paire la moins favorable (×2,2) est la plus longue de toutes (10,9 km).

Notre hypothèse, non vérifiée, est un effet de bord. Pour un long trajet sur une carte bornée, le disque de Dijkstra est tronqué par les limites de la carte : Dijkstra explore alors à peu près tout le graphe, et A* aussi, faute de nœuds à éviter. Sur une carte plus grande, ce plafond recule, ce qui expliquerait que le gain augmente avec la taille de la carte.

Sur la petite et la moyenne carte, le gain en temps est plus faible que le gain en nœuds explorés (×1,8 contre ×2,9 sur la petite), car chaque nœud coûte un calcul de haversine (fonctions trigonométriques). Sur la petite carte, ce surcoût fait parfois perdre A* face à Dijkstra. Sur la grande carte, c'est l'inverse (×7,5 en temps contre ×5,5 en nœuds) : Dijkstra y manipule beaucoup plus de mémoire, ce qui coûte cher sur une machine dont la mémoire était saturée pendant les mesures.

L'heuristique ne sert à rien quand la cible est inaccessible : il faut épuiser la composante pour le prouver.

**Le réseau réel pénalise 2-opt.** Sur les grilles symétriques, 2-opt atteint souvent l'optimum. À Paris, avec ses nombreux sens uniques, inverser un segment rallonge souvent le trajet : le segment parcouru à l'envers emprunte d'autres rues. Exemple : sur la grande carte avec 50 clients, 2-opt ne gagne que 5,5 points (25,6 % → 20,1 %).

Or-opt déplace des chaînes **sans les inverser**. Il est donc insensible à cette asymétrie et atteint la meilleure solution observée sur les trois cartes. Il est en revanche 9 à 31 fois plus lent que 2-opt à 50 clients.

Appliquer 2-opt d'abord, puis Or-opt, est à la fois le plus précis (0,8 % d'écart moyen à l'optimum) et, à 50 clients, plus rapide qu'Or-opt seul sur les trois cartes. 2-opt corrige vite les gros défauts, et Or-opt part d'une meilleure tournée et fait donc moins de passes.

**La méthode exacte n'est utilisable que pour de très petites instances.** Le temps de Held-Karp est multiplié par 4 à 10 chaque fois qu'on ajoute 2 clients, comme le prévoit le facteur `2ⁿ · n²`. Il atteint 3 à 5 ms à 12 clients, alors que l'heuristique la plus précise met 0,05 à 0,11 ms, avec moins de 1 % d'écart en moyenne. Sa mémoire en `O(2ⁿ · n)` le rend en outre inutilisable au-delà d'une vingtaine de clients. Il sert de référence pour mesurer la qualité des heuristiques, pas d'outil de production.

**Clarke & Wright est rapide et efficace, mais aveugle à la taille de la flotte.** Il économise 74 à 81 % de distance par rapport à des allers-retours, en moins de 1 ms pour 50 clients. Mais il fusionne les tournées selon les économies, sans chercher à en limiter le nombre. Il dépasse donc la flotte dans 7 configurations sur 54, alors que la capacité totale suffit largement. Pour y remédier, il faudrait une métaheuristique, ou une phase de réparation qui déplace des clients entre les tournées.

**Le vrai goulot d'étranglement est la matrice.** Sur la grande carte avec 50 clients, la matrice prend 8,1 s, alors que l'optimisation complète (2-opt puis Or-opt) prend 6,3 ms. Plus de 99,9 % du temps est donc consacré aux plus courts chemins. C'est précisément le problème que traitent les Contraction Hierarchies (Geisberger et al., 2008) : un prétraitement unique du graphe accélère ensuite chaque requête de plusieurs ordres de grandeur. C'est la piste d'amélioration la plus rentable pour ce projet.

## Article scientifique : Hart, Nilsson et Raphael (1968)

*P. E. Hart, N. J. Nilsson, B. Raphael, « A Formal Basis for the Heuristic Determination of Minimum Cost Paths », IEEE Transactions on Systems Science and Cybernetics, vol. 4, n° 2, 1968, p. 100-107.*

### Idées principales

En 1968, il existait deux familles de méthodes pour trouver un chemin de coût minimal. D'un côté, les méthodes mathématiques, comme celle de Dijkstra, explorent le graphe de façon systématique et garantissent l'optimum. De l'autre, les méthodes heuristiques issues de l'intelligence artificielle utilisent des connaissances sur le problème pour aller plus vite, sans garantie. L'article réunit les deux.

1. **La fonction d'évaluation `f(n) = g(n) + h(n)`.** L'algorithme développe toujours le nœud ouvert qui minimise `f`. Ici, `g(n)` est le coût du meilleur chemin connu depuis l'origine, et `h(n)` est une estimation du coût restant jusqu'au but. Avec `h = 0`, on retrouve une recherche à coût uniforme, équivalente à Dijkstra.
2. **L'admissibilité.** Si `h` ne surestime jamais le coût restant réel (`h(n) ≤ h*(n)`), l'algorithme trouve toujours un chemin optimal. La connaissance heuristique accélère la recherche sans sacrifier l'optimalité.
3. **La cohérence et l'optimalité de l'effort.** Les auteurs ajoutent une hypothèse de cohérence : l'estimation ne diminue pas plus vite que le coût d'un arc, soit `h(m) ≤ c(m, n) + h(n)`. Sous cette hypothèse, un nœud n'est développé qu'une fois. Surtout, A* est optimal parmi les algorithmes admissibles qui disposent de la même information : à des égalités près, tout nœud qu'il développe doit aussi l'être par n'importe lequel d'entre eux. Plus `h` est proche de `h*`, moins il y a de nœuds développés.

### Lien avec nos choix

- Nous avons pris comme heuristique la distance haversine à vol d'oiseau, avec le même rayon terrestre que celui qui sert à pondérer les arcs. Elle est donc **admissible et cohérente**, au sens exact de l'article : un trajet routier ne peut pas être plus court que la ligne droite. C'est ce qui garantit qu'A* renvoie la même distance que Dijkstra, ce que vérifient le test `TestDijkstraToMatchesTreeAndAStar` et le banc d'essai sur 125 paires réelles de Paris.
- Grâce à la cohérence, l'implémentation peut se contenter d'ignorer les entrées obsolètes du tas, comme Dijkstra, sans gérer la réouverture de nœuds déjà fermés.
- Pour isoler l'effet de `h`, nous comparons A* à `DijkstraTo`, qui est le même algorithme avec `h = 0` : même arrêt anticipé, même tas.

### Lien avec nos résultats

- **Le résultat d'optimalité se vérifie en pratique.** A* n'a jamais exploré plus de nœuds que Dijkstra, sur aucune paire.
- **La qualité de `h` compte.** Le gain croît avec la taille du graphe (×2,9 → ×5,5 en nombre de nœuds explorés), mais il varie beaucoup d'une paire à l'autre (×1,2 à ×26). La théorie dit seulement qu'une heuristique plus proche de `h*` développe moins de nœuds. Elle ne dit pas combien de nœuds on économise sur un réseau donné. Sur une carte bornée, ce gain dépend aussi de la position de l'origine et de la cible par rapport aux bords (voir « Analyse »).
- **Ce que l'article ne règle pas.** Le cadre théorique compte des nœuds développés, pas des secondes. Nos mesures montrent que le coût de calcul de `h` réduit le gain réel sur la petite carte (×1,8 en temps contre ×2,9 en nœuds), et peut même l'annuler sur certaines paires.
- **Une limite inhérente.** Si la cible est inaccessible, aucune heuristique admissible ne permet d'éviter l'exploration complète de la composante.

### Lien avec Clarke & Wright (1964)

L'heuristique des économies de Clarke et Wright repose sur une idée simple : relier directement `i` à `j` plutôt que de repasser par le dépôt fait gagner `s(i, j) = c(i, 0) + c(0, j) − c(i, j)`. Nous l'avons adaptée aux distances dirigées en ne reliant que la fin d'une tournée au début d'une autre.

Nos mesures confirment pourquoi elle reste utilisée soixante ans plus tard : 74 à 81 % d'économie par rapport aux allers-retours, en moins d'une milliseconde. Elles en montrent aussi la limite : comme elle est gloutonne, elle ne contrôle pas le nombre de tournées (7 configurations sur 54 dépassent la flotte). Une simple recherche locale dans chaque tournée ajoute en moyenne 1,1 %, et jusqu'à 7,9 %.

## Vérification

Les tests automatisés sont lancés avec `go test ./...`. Ils couvrent les invariants du graphe, les plus courts chemins et chemins inaccessibles, la matrice, l'import OSM XML avec un cas artificiel de sens unique et de route piétonne, les heuristiques dirigées et l'endpoint HTTP sur `web/demo.osm`. Ils passent avec Go `1.27.4` sur macOS/arm64 et Go `1.24.0` sur macOS/amd64 ; le module déclare Go `1.22` et n'a aucune dépendance externe.

S'y ajoutent les tests suivants :

- l'égalité Dijkstra / A* et l'arrêt anticipé de `DijkstraTo` ;
- Held-Karp contre la force brute ;
- les deux tests de non-régression de 2-opt ;
- la validation indépendante des tournées TSP et VRP, y compris ses cas de rejet ;
- le découpage OSM (routes coupées au bord de la zone, sens unique conservé) ;
- le rattachement GPS ;
- la ligne de commande : sens unique rendant une destination inaccessible, VRP irréalisable, 9 entrées invalides et codes de sortie ;
- une campagne complète du banc d'essai sur une grille.

### Essais de charge manuels

Des appels multipart à `POST /api/optimize` ont été effectués sur `map.osm`, un extrait OSM de `14 591 053` octets. Les points sont des nœuds présents sur des chemins routiers bidirectionnels de la carte. L'option `improvement=none` conserve le résultat du plus proche voisin sans passe d'amélioration locale.

| Livraisons | Dépôt | Distance rendue | Temps observé | Résultat |
|---:|---:|---:|---:|---|
| 10 | `361747` | `1 905,16 m` | environ `639 ms` | HTTP 200, tournée fermée de 12 points. |
| 100 | `361747` | `9 010,81 m` | environ `657 ms` | HTTP 200, tournée fermée de 102 points. |

Ces durées sont des mesures ponctuelles d'un appel local complet : transfert du fichier, décodage et import OSM, construction de la matrice, plus proche voisin et sérialisation JSON. Elles ne constituent ni une mesure isolée de Dijkstra, ni une médiane, ni une comparaison statistique. Le faible écart constaté ne permet pas de conclure que le coût ne dépend pas du nombre de livraisons ; l'import du même fichier est inclus à chaque appel et domine potentiellement ces mesures.

Jeu d'essai exact (clients dans l'ordre fourni à l'API ; le plus proche voisin peut produire un ordre de visite différent) :

```text
10 clients:
11876510714, 1920074474, 11037170411, 6291071056, 2625387002,
361744, 360932, 11013514391, 2301475345, 6288229357

100 clients:
11876510714, 1920074474, 11037170411, 6291071056, 2625387002, 361744, 360932, 11013514391, 2301475345, 6288229357,
253316556, 12069467154, 361715, 12361216288, 1920074453, 361740, 15035571, 11491239794, 15035572, 361735,
6402900307, 2301475507, 6194449689, 6194449688, 361055, 5688785301, 2292132681, 767557039, 15435232, 5707491924,
2292132657, 6194449687, 15435233, 792991, 8129618923, 2349988217, 5204271505, 792953, 792952, 10751008051,
361736, 11025910327, 2264971749, 2140279452, 792956, 253549475, 792955, 2140279449, 2773308820, 792954,
644147, 2264971741, 2301514744, 13678739985, 361769, 2264971743, 6190986420, 792958, 792961, 2722028093,
2264971742, 506368934, 21647887, 11876510719, 8327957147, 11037324721, 10942517510, 644154, 2650782901, 15859519,
2650782898, 644153, 644149, 15859511, 2650782909, 6188221999, 7641036057, 2650782906, 11370961579, 8975045528,
5081833754, 356385445, 361726, 1912916991, 361729, 792962, 2602173270, 6293871659, 13401465345, 2999802797,
15378799, 2650782895, 12887389935, 2650782893, 13378375872, 6151770573, 13378375873, 321922715, 21647969, 21647971
```

Les réponses sont reproductibles avec la même carte et le même code, mais les temps dépendent de la machine, de la version de Go et de l'état du processus. Pour un benchmark exploitable, répéter les mesures, séparer import et calcul de tournée, puis rapporter médiane et paramètres matériels.

## Limites et suites

Ces points sont désormais réalisés : A* et sa comparaison avec Dijkstra sur les mêmes paires, et les mesures sur un jeu de données documenté (voir « Protocole expérimental » et « Résultats »).

Il reste :

- **Accélérer la matrice**, qui représente plus de 99 % du temps de calcul. On peut paralléliser les Dijkstra (ils sont indépendants), mettre en cache les arbres entre plusieurs matrices sur le même graphe, ou mettre en œuvre les Contraction Hierarchies.
- **Contrôler le nombre de tournées du VRP.** Clarke & Wright peut dépasser la flotte alors qu'une solution existe. Une phase de réparation, ou une métaheuristique (recuit simulé, recherche tabou), permettrait de déplacer des clients entre les tournées.
- **Borner les recherches locales** par une limite de passes configurable, pour maîtriser le temps sur les grandes tournées.
- **Améliorer le rattachement GPS** : un index spatial le rendrait sous-linéaire, et on pourrait se rattacher à un point d'une route plutôt qu'à son nœud le plus proche.
- **Enrichir les données** : prendre en charge le format PBF, les restrictions de virage, et les règles d'accès propres au profil routier.
- **Vérifier l'effet de bord** supposé dans l'analyse d'A*, par exemple en comparant des paires éloignées des bords de la carte et des paires qui en sont proches.