# CLAUDE.md

## Go code style

- Group package-level constants and variables in `const ( ... )` and `var ( ... )` blocks at the top of the file, rather than scattering single `const x = ...` or `var y = ...` declarations through it.

## Tests

- Favor table-driven tests: define a slice of named cases and run each one with `t.Run(tc.name, ...)`.
