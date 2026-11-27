# Rapport technique : routage et optimisation de tournées

## Périmètre de cette première étape

Le projet comprend un graphe routier orienté, Dijkstra, la matrice de distances, le TSP par plus proche voisin, les améliorations 2-opt et Or-opt, un importeur OSM XML et une interface web locale Route Club servie par un backend Go. Les nœuds de livraison sont fournis comme identifiants OSM déjà présents dans le graphe. L'import PBF, le rattachement automatique de clients par coordonnées, A*, les restrictions de virage, le chemin routier détaillé dans la réponse API et le VRP ne sont pas inclus.

## Démarche d'implémentation

1. Définir un modèle de graphe avec liste d'adjacence. Chaque arête est dirigée ; un sens aller-retour nécessite donc deux arêtes explicites. Cela permet de représenter les sens uniques sans logique particulière dans Dijkstra.
2. Valider à l'ajout que les extrémités existent et que le poids est fini et non négatif. Ces invariants sont nécessaires au bon fonctionnement de Dijkstra.
3. Implémenter Dijkstra avec un tas binaire de la bibliothèque standard `container/heap`. L'algorithme renvoie un arbre des plus courts chemins depuis une origine, incluant les distances atteignables et les prédécesseurs pour reconstruire les itinéraires.
4. Construire la matrice en lançant Dijkstra une fois pour chaque point retenu (dépôt et clients), puis en ne recopiant que les distances vers les autres points retenus.
5. Construire une tournée gloutonne : partir du dépôt, choisir parmi les clients non visités celui dont la distance dirigée depuis le point courant est minimale, puis vérifier le retour au dépôt.
6. Importer les nœuds et chemins XML, filtrer les voies routières prévues pour un véhicule standard, puis générer un ou deux arcs selon les sens de circulation.
7. Ajouter 2-opt et Or-opt comme améliorations répétées de la tournée. Chaque candidate est évaluée à partir de la matrice dirigée ; les améliorations cessent quand une passe complète ne trouve plus de solution moins coûteuse.
8. Ajouter des tests sur des graphes et matrices construits en mémoire afin de contrôler les coûts connus, les arcs orientés, les distances inaccessibles et la validité des tournées.

## Choix d'implémentation

### Graphe

Le graphe est représenté par une table des nœuds et une table d'adjacence indexée par identifiant. Pour `V` sommets et `E` arêtes, l'espace occupé est `O(V + E)` ; l'accès à la liste des voisins est proportionnel au degré sortant. Cette représentation est adaptée aux réseaux routiers, qui sont généralement clairsemés.

Les poids sont des `float64`, ce qui permet de conserver des longueurs exprimées en mètres avec une précision suffisante pour les données routières usuelles. La structure ne lie pas encore le graphe à OSM ; l'importeur pourra créer les nœuds et arcs après avoir interprété les tags des routes.

### Import OSM XML

Le package `internal/osm` accepte un document XML via un lecteur ou un fichier `.osm`. Il collecte les coordonnées des nœuds et les références des chemins routiers, puis construit le graphe. Les segments sont pondérés par la distance haversine entre leurs coordonnées, avec un rayon terrestre moyen de `6 371 008,8 m`.

Une liste blanche de valeurs `highway` conserve les principales catégories routières (motorway à tertiary et leurs bretelles, unclassified, residential, living_street, service et road). Les voies explicitement `access=no/private`, `vehicle=no/private`, `motor_vehicle=no/private` ou `motorcar=no/private` sont écartées. `oneway=yes/true/1` crée un arc dans l'ordre des références, `oneway=-1` dans l'ordre inverse, et les autres valeurs prises en charge créent deux arcs ; un rond-point est à sens unique par défaut sauf si `oneway=no` est explicite.

Le format PBF, les tags conditionnels, les exceptions de sens uniques, les restrictions de virage et certaines règles d'accès propres à chaque pays ne sont pas interprétés. Un chemin routier faisant référence à un nœud absent provoque une erreur, plutôt qu'une importation silencieusement partielle. Pour `B` octets XML, `P` nœuds, `R` références dans les chemins conservés, `V` sommets routiers et `E` arcs produits, le temps de lecture/construction est `O(B + P + R + E)`. La mémoire utilisée est `O(P + R + V + E)` car les coordonnées XML et les chemins retenus sont conservés avant la construction finale du graphe.

### Dijkstra

Le tas binaire permet de sélectionner le sommet ayant la plus petite distance provisoire. Cette version insère une nouvelle entrée lors d'une amélioration et ignore les anciennes entrées lorsqu'elles ressortent du tas. Sa borne est `O((V + E) log(E + 1))` et son espace auxiliaire peut atteindre `O(E)` hors graphe. Pour un graphe simple, où `E` est borné par `V²`, le facteur logarithmique s'écrit aussi `O(log V)` et on retrouve la borne usuelle `O((V + E) log V)`. Une variante avec tas indexé et diminution de clé aurait une borne `O((V + E) log V)` et un espace auxiliaire `O(V)`.

L'implémentation calcule toutes les distances atteignables depuis une origine, ce qui convient à la construction de la matrice. Une destination inaccessible n'est pas associée à une distance numérique sentinelle : elle est simplement absente des résultats et `PathTo` renvoie un indicateur `reachable=false`.

### Matrice de distances

Pour `N` points de livraison, dépôt inclus, la matrice comporte `N × N` cases. Elle exécute une fois Dijkstra depuis chaque point ; le coût est donc `O(N (V + E) log(E + 1))` avec cette implémentation. Le stockage de la matrice est `O(N²)`. Les distances peuvent être asymétriques, notamment en présence de sens uniques, et les paires inaccessibles sont distinguées d'une distance nulle par un booléen de disponibilité.

Cette version réutilise le résultat d'une exécution de Dijkstra pour toutes les destinations d'une même origine. Elle ne met pas encore en cache les résultats entre des appels distincts à `Compute`.

### TSP par plus proche voisin

La tournée est construite en recherchant, à chaque étape, le client non visité au coût minimal depuis le point courant. La recherche linéaire du prochain client est répétée jusqu'à la visite des `N - 1` clients, soit `O(N²)` temps et `O(N)` espace pour l'ordre et l'ensemble des visites. Le retour au dépôt est ensuite ajouté et doit être atteignable.

Cette heuristique est simple à expliquer et rapide, mais elle ne garantit pas une tournée optimale. Avec des distances dirigées, la sélection utilise toujours le coût dans le sens réellement parcouru ; aucune symétrie n'est supposée. La méthode peut échouer à construire une tournée complète, même si d'autres ordres de visite pourraient exister : ce comportement est signalé explicitement plutôt que de retourner une tournée incomplète.

### Interface web et API

Le serveur `cmd/route-optimizer-web` sert les fichiers de `web/` et expose `GET /api/status` ainsi que `POST /api/optimize`. La requête de calcul est un formulaire multipart contenant le fichier `.osm`, un identifiant de dépôt, une liste d'identifiants de clients et une option d'amélioration. Le serveur limite l'upload à 64 Mio et la tournée à 200 points au total, dépôt inclus (199 livraisons). Il écoute par défaut sur `127.0.0.1:8080`, configurable par `PORT`, et n'est donc pas exposé sur le réseau.

L'interface affiche les métriques et l'ordre des arrêts. Le dessin du parcours est un schéma d'ordre non géographique ; l'API retourne les coordonnées des points d'arrêt, mais pas les nœuds intermédiaires de chaque plus court chemin. Le bouton de démonstration remplit l'interface et charge `web/demo.osm`; ses métriques initiales sont un aperçu illustratif jusqu'à l'envoi du formulaire au backend.

Les données de la carte réelle utilisée lors des essais sont issues d'OpenStreetMap. Pour toute redistribution des données ou cartes dérivées, conserver l'attribution OpenStreetMap et respecter la licence ODbL indiquée dans le fichier source.

### Recherche locale : 2-opt et Or-opt

Les deux fonctions reçoivent une tournée fermée et recalculent son coût depuis la matrice ; elles ne font donc pas confiance à la distance éventuellement fournie par l'appelant. Elles renvoient une nouvelle tournée et ne modifient pas la valeur passée en entrée.

2-opt remplace deux arcs non adjacents et inverse l'ordre des clients entre ces arcs. Avec des coûts asymétriques, l'inversion change aussi chaque arc interne du segment. L'implémentation inclut ces coûts inversés dans l'évaluation et refuse un mouvement si l'un des arcs requis est inaccessible. Un tableau de sommes préfixes rend l'évaluation de chaque échange constante : `O(N²)` temps par passe et `O(N)` espace auxiliaire.

Or-opt retire une chaîne contiguë de un, deux ou trois clients et la réinsère après une autre position, sans inverser son ordre. Le coût d'un déplacement ne change que les arcs autour de la chaîne et de sa nouvelle position ; chaque candidat est donc évalué en temps constant. Comme la longueur des chaînes est plafonnée à trois, une passe coûte `O(N²)` temps et l'algorithme utilise `O(N)` espace pour les tournées candidates.

Les deux méthodes choisissent la meilleure amélioration trouvée à chaque passe et s'arrêtent à un optimum local. Le nombre de passes dépend des données et n'est pas borné par un paramètre dans cette première API ; la qualité finale dépend du circuit initial et aucune optimalité globale n'est garantie.

## Vérification

Les tests automatisés sont lancés avec `go test ./...`. Ils couvrent les invariants du graphe, les plus courts chemins et chemins inaccessibles, la matrice, l'import OSM XML avec un cas artificiel de sens unique et de route piétonne, les heuristiques dirigées et l'endpoint HTTP sur `web/demo.osm`. Ils passent avec Go `1.27.4` sur macOS/amd64 ; le module déclare Go `1.22` et n'a aucune dépendance externe.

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

## Suites prévues

- Ajouter la prise en charge PBF et étendre les règles d'accès/sens uniques selon le profil routier retenu.
- Ajouter A* et comparer ses résultats à Dijkstra sur les mêmes paires.
- Décider d'une stratégie de cache des résultats de Dijkstra si plusieurs matrices sont calculées sur le même graphe.
- Ajouter une limite de passes configurable aux recherches locales pour borner les temps de calcul sur les grandes tournées.
- Mesurer temps, taille du graphe, nombre de points et qualité des tournées sur un jeu de données documenté.