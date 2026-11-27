# Spécifications fonctionnelles et techniques
## go-route-optimizer

**Projet :** Optimisation de tournées logistiques sur un réseau routier OpenStreetMap  
**Langage :** Go  
**Version :** 1.0  
**Date :** 19 octobre 2026

---

## 1. Présentation du projet

### 1.1 Contexte

L'optimisation de tournées logistiques est un problème majeur dans les secteurs du transport, de la livraison et de la gestion de flottes de véhicules. L'objectif est de déterminer des itinéraires efficaces tout en minimisant les distances parcourues et les coûts de déplacement.

Le projet `go-route-optimizer` consiste à développer une application en Go permettant de calculer des itinéraires et d'optimiser des tournées de livraison à partir d'un réseau routier réel extrait d'OpenStreetMap (OSM).

L'application s'appuiera sur des algorithmes de graphes et d'optimisation combinatoire pour résoudre les problèmes de plus court chemin, de voyageur de commerce (TSP) et de tournées de véhicules (VRP).

### 1.2 Objectifs

Les objectifs du projet sont les suivants :

- Importer et exploiter un réseau routier issu d'OpenStreetMap.
- Modéliser le réseau sous forme de graphe pondéré.
- Calculer le plus court chemin entre deux points avec Dijkstra et A*.
- Construire une matrice de distances entre un dépôt et plusieurs points de livraison.
- Construire une tournée passant par tous les clients avec une heuristique TSP.
- Améliorer une tournée grâce à une méthode de recherche locale.
- Répartir les livraisons entre plusieurs véhicules à capacité limitée.
- Comparer les performances et la qualité des algorithmes implémentés.

### 1.3 Périmètre

La première version doit couvrir :

- L'import des données routières.
- La construction du graphe.
- Les algorithmes Dijkstra et A*.
- Le calcul d'une matrice de distances.
- Le TSP avec l'heuristique du plus proche voisin.
- L'amélioration des tournées avec 2-opt.
- Une première résolution du VRP capacitaire.
- Des tests et des benchmarks comparatifs.

Les fonctionnalités avancées comme le trafic en temps réel, les fenêtres horaires, les restrictions complexes de virage et une interface graphique sont hors périmètre initial.

---

## 2. Définitions et concepts

| Terme | Définition |
|---|---|
| Graphe routier | Modèle du réseau constitué de sommets et d'arêtes. |
| Sommet | Point du graphe représentant une intersection ou un point de jonction. |
| Arête | Segment de route reliant deux sommets. |
| Poids | Coût associé à une arête, par exemple sa longueur en mètres. |
| Dijkstra | Algorithme calculant un plus court chemin avec des poids non négatifs. |
| A* | Algorithme de plus court chemin utilisant une heuristique pour guider la recherche. |
| TSP | Problème consistant à visiter tous les clients une seule fois et à revenir au dépôt en minimisant le coût total. |
| VRP | Problème consistant à répartir les livraisons entre plusieurs véhicules. |
| CVRP | Variante du VRP dans laquelle chaque véhicule possède une capacité maximale. |
| Matrice de distances | Tableau contenant les distances routières minimales entre les points considérés. |
| Plus proche voisin | Heuristique qui sélectionne à chaque étape le client non visité le plus proche. |
| 2-opt | Méthode d'amélioration locale d'une tournée par échange d'arêtes. |
| Clarke & Wright | Heuristique permettant de construire des tournées en regroupant les clients selon les économies réalisées. |

---

## 3. Utilisateurs et cas d'utilisation

L'application est principalement destinée à un utilisateur technique qui lance les calculs depuis la ligne de commande.

### 3.1 Cas d'utilisation

1. Charger un fichier contenant un réseau routier OpenStreetMap.
2. Calculer un itinéraire entre deux points.
3. Calculer les distances routières entre plusieurs points.
4. Construire une tournée de livraison pour un véhicule.
5. Améliorer une tournée existante.
6. Répartir les livraisons entre plusieurs véhicules.
7. Comparer les performances des algorithmes.

---

## 4. Exigences fonctionnelles

### 4.1 Import des données OpenStreetMap

L'application doit :

- Accepter un fichier OSM dans un format pris en charge, par exemple XML ou PBF.
- Extraire les nœuds, les chemins routiers et leurs propriétés utiles.
- Construire les connexions entre les nœuds consécutifs des routes.
- Tenir compte des sens uniques.
- Exclure les routes explicitement inaccessibles au mode de déplacement retenu.
- Conserver les identifiants et les coordonnées géographiques des nœuds.
- Signaler les erreurs de lecture ou les données invalides.

Le projet se concentre initialement sur le routage d'un véhicule routier standard.

### 4.2 Construction du graphe routier

Le réseau routier doit être représenté sous forme d'un graphe, généralement orienté pour respecter les sens de circulation.

Chaque sommet contient au minimum :

- Un identifiant unique.
- Une latitude.
- Une longitude.

Chaque arête contient au minimum :

- Le sommet de destination.
- La longueur du segment.
- Les propriétés utiles à la circulation.

Une liste d'adjacence sera utilisée pour représenter efficacement les connexions entre les sommets.

Les poids doivent être non négatifs. La première version optimisera principalement la distance parcourue, exprimée en mètres.

### 4.3 Algorithme de Dijkstra

L'algorithme de Dijkstra doit permettre de calculer le plus court chemin entre un sommet de départ et un sommet d'arrivée.

Fonctionnalités attendues :

- Initialiser les distances provisoires.
- Explorer les sommets selon leur distance cumulée minimale.
- Mettre à jour les distances des voisins.
- Reconstruire le chemin final.
- Retourner la distance totale.
- Signaler explicitement si la destination est inaccessible.

Une file de priorité doit être utilisée pour améliorer les performances.

### 4.4 Algorithme A*

L'algorithme A* doit calculer un plus court chemin en utilisant une heuristique estimant le coût restant jusqu'à la destination.

Fonctionnalités attendues :

- Utiliser une heuristique basée sur les coordonnées géographiques.
- Explorer les sommets en fonction du coût déjà parcouru et du coût estimé restant.
- Reconstruire le chemin final.
- Retourner la distance totale.
- Permettre la comparaison avec Dijkstra.

Pour garantir l'optimalité, l'heuristique doit être admissible et cohérente avec la fonction de coût utilisée. Pour une optimisation en distance routière, une distance géographique à vol d'oiseau peut servir d'heuristique.

### 4.5 Points de livraison et matrice de distances

L'application doit permettre de définir :

- Un dépôt de départ et de retour.
- Une liste de points de livraison.
- Les coordonnées ou les identifiants des nœuds associés aux points.

Si les coordonnées sont fournies, chaque point doit être rattaché à un nœud du réseau routier selon une méthode documentée.

Le système doit ensuite calculer une matrice de distances contenant les coûts des plus courts chemins entre les points.

Pour `N` points, dépôt inclus, la matrice comporte `N × N` valeurs.

Les paires inaccessibles doivent être représentées explicitement et ne doivent pas être confondues avec une distance nulle.

Les résultats déjà calculés doivent être réutilisés lorsque cela est possible afin de limiter les calculs inutiles.

### 4.6 Problème du voyageur de commerce (TSP)

L'objectif du TSP est de construire une tournée qui :

- Part du dépôt.
- Visite chaque client exactement une fois.
- Revient au dépôt.
- Minimise la distance totale parcourue.

L'algorithme du plus proche voisin sera utilisé pour construire une première solution.

À chaque étape, il sélectionne le client non visité dont la distance routière depuis le point courant est la plus faible.

Cette méthode est simple et rapide, mais ne garantit pas une solution optimale.

L'application doit retourner :

- L'ordre de visite des clients.
- La distance totale.
- Le statut de validité de la tournée.

### 4.7 Amélioration locale avec 2-opt

L'algorithme 2-opt doit améliorer une tournée construite précédemment.

Principe :

1. Sélectionner deux arêtes de la tournée.
2. Évaluer une nouvelle connexion obtenue en remplaçant ces arêtes.
3. Conserver le changement s'il réduit le coût total.
4. Répéter le processus jusqu'à ce qu'aucune amélioration ne soit trouvée ou qu'une limite soit atteinte.

La tournée doit rester valide : chaque client est visité une seule fois et le parcours revient au dépôt.

Le système doit permettre de comparer la distance avant et après amélioration.

Attention : les distances routières peuvent être asymétriques en raison des sens uniques. Dans ce cas, le calcul du coût d'un échange 2-opt doit tenir compte de l'inversion de l'ordre des segments.

### 4.8 Problème de tournées de véhicules (VRP)

Le VRP étend le TSP à plusieurs véhicules.

Chaque instance doit comporter :

- Un dépôt.
- Une liste de clients.
- Une demande pour chaque client.
- Un nombre de véhicules disponibles.
- Une capacité maximale par véhicule.

La première version doit implémenter une méthode heuristique de résolution du VRP, par exemple Clarke & Wright.

Le système doit :

- Construire plusieurs tournées.
- Respecter la capacité de chaque véhicule.
- Affecter chaque client à une seule tournée.
- Faire partir et revenir chaque véhicule au dépôt.
- Calculer la distance totale de l'ensemble des tournées.
- Retourner le nombre de véhicules utilisés.
- Signaler les instances irréalisables.

La première version ne prendra pas obligatoirement en charge les fenêtres horaires, les durées de service ou les livraisons fractionnables.

### 4.9 Comparaison des algorithmes

L'application doit proposer des expériences permettant de comparer :

- Dijkstra et A* sur les mêmes requêtes.
- Le plus proche voisin avant et après 2-opt.
- Les résultats des différentes configurations VRP.

Les mesures comprendront :

- Le temps de calcul.
- La distance totale.
- Le nombre de sommets explorés, si disponible.
- La validité des solutions.
- L'écart à une référence connue ou à la meilleure solution observée.

La référence utilisée devra être documentée. Une meilleure solution observée n'est pas nécessairement la solution optimale.

Les résultats pourront être exportés en CSV ou présentés dans un tableau lisible.

---

## 5. Exigences non fonctionnelles

### 5.1 Langage et environnement

- Le projet doit être développé en Go.
- La version de Go doit être précisée dans `go.mod` et dans la documentation.
- Les dépendances externes doivent être justifiées et documentées.

### 5.2 Qualité du code

- Le code doit être organisé en packages cohérents.
- Les fonctions doivent avoir une responsabilité claire.
- Les noms de variables, fonctions et structures doivent être explicites.
- Les erreurs doivent être retournées et traitées correctement.
- Les entrées utilisateur doivent être validées.

### 5.3 Performance

- Utiliser une liste d'adjacence pour le graphe.
- Utiliser une file de priorité pour Dijkstra et A*.
- Éviter les calculs répétés des mêmes distances.
- Mesurer les performances sur plusieurs tailles de graphes.

### 5.4 Tests et reproductibilité

- Chaque algorithme doit disposer de tests unitaires.
- Les tests doivent inclure des graphes artificiels dont la solution attendue est connue.
- Les tests d'intégration doivent utiliser un petit réseau OSM.
- Les benchmarks doivent préciser les données, paramètres et versions utilisés.

---

## 6. Architecture technique proposée

La structure initiale du dépôt est la suivante :

```text
go-route-optimizer/
├── cmd/
│   └── optimizer/
│       └── main.go
├── internal/
│   ├── osm/
│   ├── graph/
│   ├── shortestpath/
│   ├── distance/
│   ├── tsp/
│   ├── vrp/
│   └── evaluation/
├── data/
├── tests/
├── go.mod
└── README.md
```

### 6.1 Responsabilités des packages

| Package | Responsabilité |
|---|---|
| `cmd/optimizer` | Point d'entrée et commandes de l'application. |
| `internal/osm` | Lecture et extraction des données OSM. |
| `internal/graph` | Structures du graphe et liste d'adjacence. |
| `internal/shortestpath` | Implémentation de Dijkstra et A*. |
| `internal/distance` | Rattachement des points et matrice de distances. |
| `internal/tsp` | Plus proche voisin et 2-opt. |
| `internal/vrp` | Clarke & Wright et contraintes de capacité. |
| `internal/evaluation` | Benchmarks, métriques et export des résultats. |

Cette organisation est indicative et pourra évoluer selon les besoins du projet.

### 6.2 Structures de données envisagées

| Structure | Informations principales |
|---|---|
| `Node` | Identifiant, latitude, longitude. |
| `Edge` | Destination, distance, propriétés routières. |
| `Graph` | Sommets et liste d'adjacence. |
| `DeliveryPoint` | Identifiant, nœud associé, demande. |
| `Vehicle` | Identifiant, capacité maximale. |
| `Route` | Séquence des points, distance et charge totale. |
| `BenchmarkResult` | Algorithme, paramètres, durée et qualité de la solution. |

Les champs exacts seront définis pendant la conception technique.

---

## 7. Interface en ligne de commande

L'application pourra proposer les commandes suivantes :

| Commande | Fonction |
|---|---|
| `import-osm` | Charger et valider un fichier OSM. |
| `route` | Calculer un itinéraire avec Dijkstra ou A*. |
| `tsp` | Construire une tournée TSP et appliquer éventuellement 2-opt. |
| `vrp` | Calculer des tournées pour plusieurs véhicules. |
| `benchmark` | Exécuter des tests comparatifs. |

Exemples indicatifs :

```bash
go run ./cmd/optimizer route \
  --map data/city.osm.pbf \
  --from 1001 \
  --to 2050 \
  --algorithm astar
```

```bash
go run ./cmd/optimizer tsp \
  --map data/city.osm.pbf \
  --depot 1001 \
  --algorithm nearest-neighbor \
  --improve 2-opt
```

```bash
go run ./cmd/optimizer vrp \
  --map data/city.osm.pbf \
  --depot 1001 \
  --vehicles 3 \
  --capacity 100
```

Ces exemples illustrent l'interface envisagée. Les options définitives devront correspondre aux fonctionnalités effectivement implémentées.

---

## 8. Entrées et sorties

### 8.1 Entrées

Le système doit accepter :

- Un fichier OSM.
- Un dépôt.
- Une liste de points de livraison.
- Les demandes des clients pour le VRP.
- Le nombre de véhicules et leurs capacités.
- L'algorithme à utiliser.
- Les paramètres facultatifs des algorithmes.

### 8.2 Sorties

Pour un itinéraire :

- Le chemin ordonné.
- La distance totale.
- Le statut du calcul.
- Le temps d'exécution.

Pour une tournée TSP :

- L'ordre de visite des clients.
- La distance totale.
- La distance avant et après amélioration, si 2-opt est utilisé.

Pour un VRP :

- Les tournées de chaque véhicule.
- Les clients affectés à chaque tournée.
- La charge de chaque véhicule.
- La distance totale et le nombre de véhicules utilisés.

Pour un benchmark :

- Les paramètres de l'expérience.
- Les métriques mesurées.
- Les résultats comparatifs.

---

## 9. Tests et critères d'acceptation

| ID | Test | Critère d'acceptation |
|---|---|---|
| T01 | Dijkstra sur un graphe connu | Le coût et le chemin minimaux sont corrects. |
| T02 | A* sur le même graphe | Le coût optimal correspond à celui de Dijkstra. |
| T03 | Destination inaccessible | Le système retourne un statut d'échec explicite. |
| T04 | Sens unique | Aucun chemin ne passe dans le sens interdit. |
| T05 | Matrice de distances | Les distances sont cohérentes avec les plus courts chemins. |
| T06 | TSP | Chaque client est visité une fois et le dépôt est le point de départ et de retour. |
| T07 | 2-opt | La tournée reste valide et la distance ne s'accroît pas lorsque seules les améliorations sont acceptées. |
| T08 | VRP capacitaire | Chaque client est affecté une seule fois et les capacités sont respectées. |
| T09 | Entrées invalides | Le système renvoie une erreur explicite. |
| T10 | Benchmark | Les mesures sont exportées dans un format documenté. |

Les tests devront d'abord être réalisés sur des graphes artificiels, puis sur un réseau routier OpenStreetMap de petite taille.

---

## 10. Complexité algorithmique

Les complexités suivantes sont indicatives et dépendent des structures de données utilisées.

| Algorithme | Complexité indicative | Remarque |
|---|---|---|
| Dijkstra avec tas binaire | `O((V + E) log V)` | Avec une liste d'adjacence et des poids non négatifs. |
| A* | Dépend du graphe et de l'heuristique | L'heuristique influence fortement le nombre de sommets explorés. |
| Matrice de distances | Dépend du nombre de points et de la méthode | Plusieurs calculs de plus court chemin peuvent être nécessaires. |
| Plus proche voisin | `O(N²)` | Avec une recherche linéaire du prochain client. |
| 2-opt | `O(N²)` par passe typique | Le nombre de passes dépend de la stratégie d'arrêt. |
| Clarke & Wright | Souvent `O(N² log N)` | Avec calcul et tri des économies ; les variantes diffèrent. |

Avec :

- `V` : nombre de sommets du graphe.
- `E` : nombre d'arêtes.
- `N` : nombre de points de livraison, dépôt inclus.

Le rapport devra préciser les hypothèses retenues et les complexités correspondant aux implémentations réelles.

---

## 11. Protocole d'évaluation

Les expériences devront suivre une méthode reproductible.

1. Sélectionner une ou plusieurs zones géographiques OpenStreetMap.
2. Documenter les fichiers et les paramètres utilisés.
3. Préparer plusieurs instances avec un nombre croissant de sommets et de clients.
4. Comparer Dijkstra et A* sur les mêmes paires origine-destination.
5. Comparer la tournée du plus proche voisin à celle obtenue après 2-opt.
6. Évaluer les tournées VRP selon leur distance totale, leur nombre de véhicules et le respect des capacités.
7. Répéter les mesures de temps et utiliser une statistique pertinente, comme la médiane.
8. Présenter les résultats sous forme de tableaux ou de graphiques.
9. Analyser les compromis entre qualité de solution, temps de calcul et complexité.

Les tests doivent être réalisés dans des conditions comparables, avec la même machine et la même configuration lorsque cela est possible.

---

## 12. Hypothèses, limites et risques

| Risque ou limite | Mesure prévue |
|---|---|
| Données OSM incomplètes ou volumineuses | Commencer par une petite zone et valider les données chargées. |
| Rattachement incorrect d'un client au réseau | Définir une méthode de rattachement et tester les cas limites. |
| Sens uniques non respectés | Construire un graphe orienté selon les propriétés routières. |
| A* ne garantit pas l'optimalité avec une mauvaise heuristique | Utiliser une heuristique admissible et cohérente. |
| Distances asymétriques | Ne pas supposer que la distance de A vers B égale celle de B vers A. |
| Heuristiques non optimales | Comparer les solutions à des références et documenter les limites. |
| VRP irréalisable | Détecter les demandes incompatibles avec les capacités disponibles. |
| Temps de calcul élevé | Mesurer séparément l'import, le routage, la matrice et l'optimisation. |

---

## 13. Livrables attendus

Les livrables du projet sont :

- Le code source Go.
- Le fichier `go.mod`.
- Le chargement des données OpenStreetMap.
- La construction du graphe routier.
- Les implémentations de Dijkstra et A*.
- Le calcul de la matrice de distances.
- L'implémentation du TSP avec le plus proche voisin.
- L'amélioration des tournées avec 2-opt.
- Une première implémentation du VRP capacitaire.
- Les tests unitaires et d'intégration.
- Un jeu de données OSM documenté.
- Les résultats des benchmarks.
- Un README contenant les instructions d'installation et d'utilisation.
- Un rapport présentant les articles scientifiques étudiés, les complexités et l'analyse des résultats.

---

## 14. Organisation du travail

Le projet peut être découpé en plusieurs lots :

| Lot | Travail |
|---|---|
| 1 | Étude des graphes et import OSM. |
| 2 | Construction du graphe et implémentation de Dijkstra. |
| 3 | Implémentation de A* et comparaison avec Dijkstra. |
| 4 | Rattachement des points de livraison et matrice de distances. |
| 5 | Implémentation du TSP avec plus proche voisin. |
| 6 | Amélioration des tournées avec 2-opt. |
| 7 | Implémentation du VRP capacitaire. |
| 8 | Tests, benchmarks et rédaction du rapport. |

Les lots 2 et 3 peuvent être développés en parallèle après stabilisation du modèle de graphe. Les lots TSP et VRP peuvent également être développés en parallèle lorsque la matrice de distances est disponible.

---

## 15. Définition de terminé

Le projet sera considéré comme terminé lorsque :

- Les fonctionnalités obligatoires seront implémentées.
- Les tests d'acceptation seront validés.
- Un itinéraire correct pourra être calculé sur un réseau routier OSM documenté.
- Une tournée TSP valide pourra être construite et améliorée.
- Une solution VRP respectant les contraintes de capacité pourra être produite pour les instances réalisables.
- Les algorithmes pourront être comparés à l'aide de mesures reproductibles.
- Les résultats, hypothèses, limites et choix techniques seront expliqués dans le README et le rapport final.
