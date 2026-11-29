# bunki

bunki is a desktop app for starting agent tasks and following each one through. It
builds on koto (workflow engine), shirabe (workflow skills) and niwa (workspace
manager), all in the tsukumogami org.

## Repo Visibility: Public

## Default Scope: Tactical

## State

The repository is a skeleton: `LICENSE`, `README.md`, this file, `.gitignore`,
`.github/dependabot.yml` and a CI check. The CI job lists those files as required;
add a file to its list when it becomes required too. No language, framework or
build is chosen yet, so there is no code to build or test.
When the first code lands, add its build and test commands here and its checks to
`.github/workflows/ci.yml`.

## Conventions

- Commit messages and pull request titles follow Conventional Commits
  (`feat:`, `fix:`, `chore:`, `docs:`, `ci:`).
- Pull requests are squash-merged; the commit takes the pull request's title and body.
- No emojis in code or committed documentation.
- No AI attribution or co-author lines in commits or pull requests.

## CI

`.github/workflows/ci.yml` runs one job, `skeleton`, on every pull request and on
pushes to `main`. It checks that the required files exist and aren't empty, that
`LICENSE` is the unmodified Apache-2.0 text, that every YAML file parses, and runs
actionlint on the workflows. Add a language's build and tests as separate jobs, and
keep the `skeleton` job's name, since branch protection may require it by name.
