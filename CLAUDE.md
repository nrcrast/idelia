# Rules for this repository

[docs/contributing.md](docs/contributing.md) has the guidelines. These matter in every change:

- **One name for each feature.** The table under "Names" in docs/contributing.md is the only list. Use those names in the
  program, the documentation, messages, tests, specs and pull requests. Before you add a feature, add its name there.
  `TestNames` in `internal/ui` looks for some of the names to avoid. Add a pattern when a name is retired.
- **A screen, its page in `docs` and the heading have the same name.** A page is about one feature, and its headings are
  short, because the sidebar shows them.
- **Commands, config settings and the plugin interface keep their names,** so that nothing breaks.
- **The documentation describes the present,** not how idelia was before.
- **An address in the documentation that goes away leads on** to the new one. Copies of idelia in use open it. See
  `docs/usage.html`.
