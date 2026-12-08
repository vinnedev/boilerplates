# Working with this catalog

This repository holds service boilerplates: runnable code with a README in every folder and a `boilerplate.json` manifest. Write code, guides, prompts, filenames and examples in English. The code is the source of truth, and a README that disagrees with it is a defect to fix in the same change.

## When starting a new project

Follow these steps in order. Ask questions in the language the person is using, one or two at a time, and never ask what the conversation already answered.

1. Read the catalog with `python3 scripts/catalog.py list --json`. It returns the triage questions and every manifest.
2. Compare what the person described with `use_when`, `avoid_when` and `signals` of every manifest. Ask the `triage` questions that are still open and that would change the choice. Each question carries a `why`: say it when the reason is not obvious.
3. Choose the boilerplate and say why in one or two sentences, including what was ruled out. When the system needs two kinds, such as an API and a worker, propose one project per boilerplate. When nothing fits, say so and name the closest one and what would have to change. Do not force a fit.
4. Run `python3 scripts/catalog.py show <id>`. Settle every input and every option with the person. Recommend a value for each option from what they said, and keep only the options they need: every extra transport or middleware is code to maintain.
5. Create the project with `python3 scripts/catalog.py new <id> <destination> --set ... --option ...`. The destination must not exist. Let the build and test step run, and stop to report if it fails.
6. In the new project, read its `README.md` and `AGENTS.md` first. Then ask the `discovery` questions of the manifest that are still open, because their answers decide the domain code: each one points to the README that explains the decision.
7. Replace the example domain with the real one by following the recipes the README links. Do not keep the example next to the real domain.
8. Run the project's full check, such as `make check`, and report what ran and what did not.

## When changing a boilerplate

1. Follow the `AGENTS.md` and the READMEs of that boilerplate. Folder layout, file names and dependency direction are part of the contract with the projects created from it.
2. Keep every README, `.env.example`, compose file and `boilerplate.json` in step with the code in the same change. A new option needs its `paths`, `lines` and `env_prefixes` so the script can remove it.
3. Prefer the standard library. A dependency is added at its latest stable version, with the vulnerability scan clean, and images and CI actions stay pinned by digest or commit. Verify versions against the registry instead of memory.
4. No comments in code or configuration files. Names carry the intent, and context goes in the README or the pull request.
5. Before delivering, run the boilerplate's own check and, at the root, `python3 scripts/catalog.py validate` and `python3 -m unittest scripts/test_catalog.py`.

## When adding a boilerplate

Follow [adding a boilerplate](README.md#adding-a-boilerplate). A new boilerplate starts as `experimental`. The maintainer promotes it to `stable` after a project created from it has run in production.
