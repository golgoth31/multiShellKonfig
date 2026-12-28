# Spécification de conception — Durcissement du CLI multiShellKonfig

Date : 2026-12-28  
Statut : En revue

## Contexte et objectifs

Corriger les vulnérabilités, les crashes, les pertes de données potentielles et les problèmes de performance identifiés dans le CLI, sans réécrire son architecture globale.

La solution retenue est une couche de sécurité centralisée avec des refactorings ciblés et des tests de non-régression.

## Décisions validées

- Centraliser les validations de chemins, le confinement des fichiers et les écritures atomiques dans une couche partagée.
- Ne jamais initialiser ou écraser la configuration applicative lorsqu'une erreur de lecture autre que l'absence du fichier se produit.
- Confiner strictement les chemins de certificats, clés et CA au répertoire du kubeconfig ; refuser les sorties via `../` ou les liens symboliques.
- Valider les namespaces et les IDs avant toute construction de chemin. Les nouveaux IDs restent des UUID ; les IDs existants doivent être des segments de chemin sûrs.
- Écrire les fichiers sensibles atomiquement en `0600` et les répertoires en `0700`, sans suivre de lien symbolique dangereux.
- Ne plus permettre à `MSK_REQID` de désigner une destination arbitraire ; utiliser un canal de résultat avec un token opaque dans un espace temporaire privé.
- Ne pas exécuter les plugins d'authentification `exec` sans option explicite. La completion reste locale, non interactive et sans requête réseau automatique.
- Conserver les comportements normaux, hors confinements de sécurité et options de sécurité nécessaires.

## Architecture cible

### Configuration applicative

Le chargement de `~/.kube/msk/config.yaml` distingue l'absence du fichier des autres erreurs. La création initiale utilise les permissions restrictives existantes, et les écritures ultérieures sont atomiques.

### Kubeconfigs et génération des contexts

Le package `pkg/konfig` centralise le chargement, la validation et la génération des kubeconfigs. La génération refuse les contexts, authinfos ou clusters manquants au lieu de produire une configuration invalide.

Les références de certificats, clés et CA sont résolues relativement au kubeconfig, puis leur résolution physique est confinée à ce répertoire. Les namespaces sont validés selon les règles Kubernetes et les IDs sont empêchés de contenir des séparateurs ou des traversals.

### Couche de fichiers sécurisée

Une couche partagée fournit les opérations nécessaires de confinement, de création de répertoires et d'écriture atomique. Elle gère les permissions existantes, les liens symboliques et les erreurs sans masquer les causes.

### Commandes et wrappers

Les commandes utilisent les helpers partagés et retournent des erreurs au lieu de paniquer. Le canal de résultat des wrappers n'accepte plus de chemin arbitraire fourni par l'environnement.

Les wrappers Bash et Zsh quotent les arguments et les variables, propagent le statut de la commande et utilisent un protocole de résultat cohérent. La completion des namespaces ne déclenche pas de requête au cluster.

## Gestion des erreurs et performance

- Les appels réseau utilisent un `context.Context` avec deadline.
- La completion évite les chargements et requêtes réseau répétés lorsque cela est possible.
- Les erreurs de fichiers, de parsing et de validation sont propagées avec leur cause.
- Les wrappers retournent le statut réel de `msk-bin`.

## Tests

- Tests unitaires table-driven pour les traversals, les liens symboliques, les permissions, les configurations malformées et les contexts manquants.
- Tests d'intégration Bash/Zsh pour les arguments avec espaces, la propagation des erreurs et le canal de résultat.
- Tests vérifiant que les plugins `exec` ne s'exécutent pas sans opt-in explicite.

## Vérification

Exécuter `gofmt`, `go test ./...` et le linter du projet si disponible. Aucun changement de dépendances ou refactoring sans rapport avec ce durcissement n'est prévu.
