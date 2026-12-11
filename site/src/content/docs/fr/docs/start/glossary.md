---
title: Glossaire
description: Les mots employés dans cette documentation, expliqués sans jargon.
---

**`.env`**
: Un fichier qui contient les secrets et réglages du projet (clés d’API, mots de passe), sous forme de lignes `NOM=valeur`. Il ne doit jamais être enregistré dans Git : listez-le dans `.gitignore`.

**`.gitignore`**
: Un fichier qui liste ce que Git ne doit jamais enregistrer, comme `.env` ou `node_modules`.

**`AGENTS.md`**
: Un fichier texte à la racine d’un projet, que les assistants IA lisent au début de chaque session. Il contient des consignes pour eux. Voir [Avec un assistant IA](/fr/docs/start/ai-assistants/).

**Branche**
: Une ligne de travail séparée dans un dépôt Git. `main` est en général la principale.

**Build**
: Transformer le code source en ce qui s’exécute vraiment (une application, un site). Un build en échec veut dire que le projet ne peut pas être produit en l’état.

**CI (intégration continue)**
: Des vérifications automatiques lancées à chaque modification du code. Elles tournent en général sur un serveur après un push (GitHub Actions, par exemple). hugin-ci les lance sur votre ordinateur, avant le push.

**Code mort**
: Du code que plus rien n’utilise. Il faut quand même le lire et l’entretenir.

**Commit**
: Un instantané enregistré de vos modifications, avec un message qui les décrit. Il reste sur votre ordinateur tant que vous ne l’avez pas poussé.

**Complexité**
: Une mesure du nombre de chemins qu’une fonction peut prendre (chaque `if`, boucle ou cas en ajoute un). Une fonction très complexe est difficile à lire et à tester. La [barrière qualité](/fr/docs/quality-gate/) bloque un push qui fait dépasser la limite à une fonction.

**Couverture**
: La part du code que les tests exécutent vraiment. Du code qu’aucun test n’exécute peut casser sans que personne ne le remarque.

**Dégradation**
: Dans hugin-ci, une mesure qui s’est dégradée à cause de votre push : plus de complexité, moins de couverture, du nouveau code dupliqué. Elle bloque le push, sauf si vous l’[acceptez](/fr/docs/quality-gate/accepting/).

**Dépôt (repository, repo)**
: Un projet suivi par Git : ses fichiers et tout leur historique.

**Git**
: L’outil qui garde chaque version des fichiers de votre projet et permet de revenir à n’importe laquelle.

**GitHub**
: Un site qui héberge des dépôts Git en ligne, pour les partager, les déployer ou y travailler à plusieurs.

**Hook (hook Git)**
: Un petit programme que Git lance à un moment précis, par exemple juste avant un commit ou un push. S’il échoue, Git annule l’action. hugin-ci fonctionne avec des hooks.

**Lint**
: Une vérification automatique du style du code et des erreurs courantes, sans exécuter le code.

**Mode agent**
: Le mode dans lequel un assistant IA (Cursor, Claude Code, Windsurf, Copilot, Codex) lance lui-même des commandes dans un terminal, au lieu de seulement proposer du code. Dans ce mode, il lance `git commit` et `git push`, donc hugin-ci vérifie son travail.

**Push**
: Envoyer vos commits vers un dépôt distant, en général sur GitHub.

**Secret**
: Tout ce qui donne un accès et doit rester privé : une clé d’API, un jeton, un mot de passe, une clé privée.

**Terminal**
: Une fenêtre où l’on tape des commandes au lieu de cliquer. Les éditeurs de code en ont un intégré (menu **Terminal → New Terminal**).

**Test**
: Un petit programme qui vérifie qu’une partie de votre code donne le résultat attendu. Quand un test échoue, quelque chose qui marchait ne marche plus.

**Workflow (GitHub Actions)**
: Un fichier dans `.github/workflows` qui indique à GitHub quelles vérifications lancer après un push. hugin-ci vérifie ces fichiers avant le push, et peut [les exécuter sur votre ordinateur](/fr/docs/run-workflows-locally/).
