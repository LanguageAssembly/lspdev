# lspdev agent guide

lspdev checks and tests Language Server Protocol servers. It is part of The Language Assembly, and its exit classes, JSON envelope and suite format are the shared contract for the sibling kits.

## Before you change something

- Read [the architecture](docs/contributing/architecture.md) for the package layout and design rules.
- Read [the rules guide](docs/contributing/rules.md) before adding or changing a conformance rule. Each rule needs a spec section, a lab fault, and passing and failing tests.
- Do not edit `*_gen.go` files. Regenerate them as described in [the codegen guide](docs/contributing/codegen.md).
- Exit classes never change meaning. Scripts and agents branch on them.
- `docs/schemas/suite.v1.json` must stay identical to `internal/scenario/schema/suite.v1.json`.

## Before you finish

- Run `xdrun ci`, the same gate that CI runs.
- Add user-visible changes to the `Unreleased` section of `CHANGELOG.md`.
- Do not edit version numbers by hand. `xdrun prepare-release` updates all of them.
