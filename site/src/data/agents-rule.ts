// The rule to paste into AGENTS.md, shown on the homepage and in the docs
// (docs/start/ai-assistants). tests/agents-rule.test.mjs keeps them in step.
import type { Locale } from '../i18n/index.ts';

export const agentsRule: Record<Locale, string> = {
  en: `## Checks before commit and push (hugin-ci)

This project is checked by hugin-ci on every commit and push.

- Never run \`git commit --no-verify\`, \`git push --no-verify\`, or set \`HUGIN_CI_SKIP\`.
- When a commit or push is blocked, read the "Why it failed" section, fix the
  cause in the code, and run the command again.
- Never put an API key, token or password in the code. Read it from an
  environment variable, and keep \`.env\` in \`.gitignore\`.
- Don't change a test just to make it pass. If you think the test is wrong,
  ask me first.
- Before pushing, you can run \`hugin-ci verify\` to run the same checks
  without pushing.`,
  fr: `## Vérifications avant commit et push (hugin-ci)

Ce projet est vérifié par hugin-ci à chaque commit et à chaque push.

- N'utilise jamais \`git commit --no-verify\`, \`git push --no-verify\`, ni \`HUGIN_CI_SKIP\`.
- Quand un commit ou un push est bloqué, lis la section « Pourquoi l'échec »,
  corrige la cause dans le code, puis relance la commande.
- Ne mets jamais de clé d'API, de jeton ou de mot de passe dans le code. Lis-les
  depuis une variable d'environnement, et garde \`.env\` dans \`.gitignore\`.
- Ne modifie pas un test juste pour qu'il passe. Si tu penses que le test est
  faux, demande-moi d'abord.
- Avant de pousser, tu peux lancer \`hugin-ci verify\` pour exécuter les mêmes
  vérifications sans pousser.`,
};
