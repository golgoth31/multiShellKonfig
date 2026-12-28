# Spécification de conception — Durcissement du CLI multiShellKonfig

Date : 2026-12-28
Statut : En revue

## Contexte et objectifs

Corriger les vulnérabilités, les crashes, les pertes de données potentielles et les problèmes de performance identifiés dans le CLI, sans réécrire son architecture globale.

La solution retenue est une couche de sécurité centralisée avec des refactorings ciblés et des tests de non-régression.

## Décisions validées

- Centraliser les validations de chemins, le confinement des fichiers et les écritures atomiques dans une couche partagée.
- Ne jamais initialiser ou écraser la configuration applicative lorsqu'une erreur de lecture autre que l'absence du fichier se produit.
- Confiner par défaut les fichiers `certificate-authority`, `client-certificate`, `client-key` et `tokenFile` au répertoire du kubeconfig ; refuser les sorties via `../`, un chemin absolu ou un lien symbolique, sauf option explicite `--allow-external-files`. Les chemins absolus et les liens qui restent dans ce répertoire sont acceptés.
- Valider les namespaces et les IDs avant toute construction de chemin. Les nouveaux IDs restent des UUID ; les IDs existants doivent être des segments de chemin sûrs.
- Écrire les fichiers sensibles atomiquement en `0600` et les répertoires créés ou gérés par msk en `0700`, sans suivre de lien symbolique sous le répertoire de base. Le répertoire de base est de confiance : il peut être atteint par un lien (`~/.kube` géré par des dotfiles), et les permissions d'un répertoire qui n'appartient pas à msk ne sont jamais modifiées.
- Ne plus permettre à `MSK_REQID` de désigner une destination arbitraire ; utiliser un fichier de résultat créé par `genid` dans un répertoire temporaire privé (`0700`), dont le chemin est validé avant écriture.
- Ne pas exécuter les plugins d'authentification `exec` sans option explicite `--allow-exec`. `msk namespace <nom>` n'exécute aucun plugin et ne demande donc pas l'option. La completion reste locale, non interactive et sans requête réseau automatique.
- Conserver les comportements normaux, hors confinements de sécurité et options de sécurité nécessaires.

## Architecture cible

### Configuration applicative

Le chargement de `~/.kube/msk/config.yaml` distingue l'absence du fichier des autres erreurs. La création initiale utilise les permissions restrictives existantes, et les écritures ultérieures sont atomiques.

### Kubeconfigs et génération des contexts

Le package `pkg/konfig` centralise le chargement, la validation et la génération des kubeconfigs. La génération refuse les contexts, authinfos ou clusters manquants au lieu de produire une configuration invalide.

Les références de certificats, clés, CA et tokens sont résolues relativement au kubeconfig, puis leur résolution physique est confinée à ce répertoire. Seules celles du context courant sont lues ; leur contenu est intégré au kubeconfig généré, ce qui fige les tokens jusqu'à la prochaine sélection du context. Les namespaces sont validés selon les règles Kubernetes et les IDs sont empêchés de contenir des séparateurs ou des traversals.

### Couche de fichiers sécurisée

Une couche partagée fournit les opérations nécessaires de confinement, de création de répertoires et d'écriture atomique. Elle distingue le répertoire de base, de confiance, du nom demandé, qui ne l'est pas, et signale les erreurs avec le chemin concerné.

### Commandes et wrappers

Les commandes utilisent les helpers partagés et retournent des erreurs au lieu de paniquer. Le canal de résultat des wrappers n'accepte plus de chemin arbitraire fourni par l'environnement.

Les wrappers Bash et Zsh quotent les arguments et les variables, propagent le statut de la commande et utilisent un protocole de résultat cohérent. La completion des namespaces ne déclenche pas de requête au cluster et ne propose donc que le namespace courant.

## Gestion des erreurs et performance

- Les appels réseau utilisent un `context.Context` avec deadline : 10 secondes, ou 5 minutes avec un plugin `exec` pour permettre une connexion interactive.
- La completion évite les chargements et requêtes réseau répétés lorsque cela est possible.
- Les erreurs de fichiers, de parsing et de validation sont propagées avec leur cause.
- Les wrappers retournent le statut réel de `msk-bin`.

## Tests

- Tests unitaires table-driven pour les traversals, les liens symboliques, les permissions, les configurations malformées et les contexts manquants.
- Tests d'intégration Bash/Zsh pour les arguments avec espaces, la propagation des erreurs et le canal de résultat.
- Tests vérifiant que les plugins `exec` ne s'exécutent pas sans opt-in explicite.

## Vérification

Exécuter `gofmt`, `go test ./...` et le linter du projet si disponible. Aucun changement de dépendances ou refactoring sans rapport avec ce durcissement n'est prévu.
