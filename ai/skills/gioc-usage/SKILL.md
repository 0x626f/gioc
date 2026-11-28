---
name: gioc-usage
description: Use the gioc inversion-of-control container (github.com/0x626f/gioc) correctly from another Go project. Read it before writing, changing, reviewing or debugging code that imports gioc — wiring modules and providers, declaring tokens and constructors, resolving dependencies, handling gioc errors, or testing wired code. It covers the token rules, module visibility, scopes, the Run lifecycle and the common mistakes. It is not for changing gioc itself; that is governed by the repository's AGENTS.md and go-style skill.
---

# Using gioc as a dependency

gioc wires a Go application from **modules** of **providers**. A
**container** validates the whole graph once in `Run`, creates every
singleton, and then serves dependencies through `Resolve`/`Get`.

The facts below describe the current API. When they disagree with the gioc
version pinned in the consuming project's `go.mod`, read that version's
source in the module cache (`go env GOMODCACHE`) and follow it.

## 1. The model

| Piece | API | Notes |
| --- | --- | --- |
| Token | `gioc.Token` (a `string`) | Identifies a provider within a module, and a module within a container. |
| Value provider | `gioc.ValueProvider[T](token, value, exported)` | An existing value. Always `Singleton`. |
| Factory provider | `gioc.FactoryProvider[T](token, gioc.Factory[T]{…}, exported)` | Built by a `gioc.Constructor[T]`, a `func(gioc.Injections) (T, error)`. |
| Module | `gioc.NewModule(token)`, then `.Import(…)`, `.Provide(…)`, `.Global()` | All return `*Module`, so calls chain. |
| Container | `gioc.NewContainer()`, `AddModules`, `Run`, `Resolve`, `gioc.Get[T]` | Always create it with `NewContainer`; the zero `Container` is not usable. |

`gioc.Factory[T]` has three fields:

- `Injects []Token`: the dependency tokens, built with `gioc.Inject(…)`.
- `ValueScope Scope`: `gioc.Singleton` (the zero value) or `gioc.Prototype`.
- `Constructor Constructor[T]`: required. Without it, `Run` fails with `ErrMissingConstructor`.

`gioc.NewFactory(injects, scope, constructor)` builds the same value.

## 2. Tokens

- An empty token is derived from `T` by `gioc.CreateToken[T]()`. The result is
  package-qualified, and `T` and `*T` are different:
  `CreateToken[*Pool]()` is `"*example.com/app/database.Pool"`, and
  `CreateToken[Pool]()` is `"example.com/app/database.Pool"`.
- `T` must be a named struct or a pointer to one. For any other type
  (interfaces, slices, maps, `string`), deriving the token panics with
  `ErrInvalidTokenType`. Pass an explicit token instead.
- Resolve with the **same type the provider was declared with**. If the
  provider is `ValueProvider[*Logger]("", …)`, its token is
  `CreateToken[*Logger]()`, not `CreateToken[Logger]()`.
- Declare each token once, as a package-level variable or constant next to
  its provider, and reference that everywhere. Don't repeat string literals.

## 3. Visibility rules

When a provider in module `M` injects a token, gioc looks in this order:

1. `M`'s own providers, exported or not.
2. The **exported** providers of `M`'s **direct** imports. Imports are not
   transitive: if `A` imports `B` and `B` imports `C`, `A` cannot see `C`.
3. The **exported** providers of every **global** module (`.Global()`). A
   global module does not pass on its own imports.

So:

- Set `exported` to `true` for anything another module, or a global
  consumer, needs.
- The first match wins, so a local provider shadows an imported or global
  one.
- `Resolve(token, modules…)` uses the same rules from each given module, in
  order. With no modules it searches the root modules passed to
  `AddModules`. It only accepts modules the container knows; otherwise it
  returns `ErrUnknownModule`.

## 4. Registration rules (each one makes `Run` fail)

- Module tokens are unique within a container (`ErrDuplicateModule`). Create
  each module **once** and pass that same `*Module` to every importer. Don't
  call a module's constructor twice.
- A token is provided at most once per module (`ErrDuplicateProvider`).
- A provider value belongs to one module (`ErrProviderAlreadyAssigned`).
  Build providers inside the module's constructor, not as shared package
  variables.
- No nil modules or providers, including typed nil pointers
  (`ErrNilModule`, `ErrNilProvider`).
- No import cycles (`ErrCircularModule`) and no dependency cycles
  (`ErrCircularDependency`).
- Every injected token must be visible (`ErrMissingDependency`).

A module collects all of its registration errors, and `Run` reports them
together.

## 5. Lifecycle

```text
NewContainer → build modules → AddModules → Run (once) → Resolve / Get
```

- `Run` validates everything first. Then it calls every **Singleton**
  constructor, each exactly once per container, with dependencies before
  the providers that inject them.
- `Run` never calls a **Prototype** constructor. Each `Resolve` of a
  prototype, and each injection of it into another provider, builds a new
  value.
- `Run` runs once. Later calls return the same result. A failed container
  stays failed: build a new one.
- **Don't change modules after `Run`.** That means no `Provide`, `Import` or
  `Global`. `AddModules` after `Run` has started returns
  `ErrRegistrationClosed`.
- **Constructors must not call `Run`.** A constructor that calls
  `Resolve`/`Get` during `Run` gets `ErrContainerNotReady`, so take
  dependencies through `Injects` instead.
- After a successful `Run`, `Resolve` and `Get` are safe for concurrent use.
  After a failed `Run`, they return `ErrContainerNotReady` wrapping the
  failure.

## 6. Recommended wiring layout

Following go-style, each package that takes part in wiring keeps it in
`<package>.module.go`. The file exports the package's tokens, its
constructors with their injection lists, and a module constructor that
receives the modules it imports:

```go
// users.module.go
package users

import (
	"example.com/app/database"
	"example.com/app/logging"

	"github.com/0x626f/gioc"
)

// ServiceToken identifies the *Service provider.
var ServiceToken = gioc.CreateToken[*Service]()

// ServiceInjects lists the dependencies of NewService, in order.
var ServiceInjects = gioc.Inject(database.PoolToken, logging.LoggerToken)

// NewService builds a Service from its injections.
func NewService(deps gioc.Injections) (*Service, error) {
	pool, err := gioc.Resolve[*database.Pool](database.PoolToken, deps)
	if err != nil {
		return nil, err
	}
	logger, err := gioc.Resolve[*logging.Logger](logging.LoggerToken, deps)
	if err != nil {
		return nil, err
	}
	return &Service{pool: pool, logger: logger}, nil
}

// NewModule returns the users module. Call it once per container.
func NewModule(databaseModule *gioc.Module) *gioc.Module {
	return gioc.NewModule("users").
		Import(databaseModule).
		Provide(gioc.FactoryProvider[*Service]("", gioc.Factory[*Service]{
			Injects:     ServiceInjects,
			Constructor: NewService,
		}, true))
}
```

```go
// main.go: build every module once, then run.
loggingModule := logging.NewModule()   // Global(): exports *Logger to everyone
databaseModule := database.NewModule() // exports *Pool
usersModule := users.NewModule(databaseModule)

container := gioc.NewContainer()
if err := container.AddModules(loggingModule, databaseModule, usersModule); err != nil {
	return err
}
if err := container.Run(); err != nil {
	return fmt.Errorf("wire application: %w", err)
}
service, err := gioc.Get[*users.Service](container, users.ServiceToken, usersModule)
```

Guidelines:

- Make infrastructure that almost every module needs (config, logging)
  a global module, and export its providers. Use explicit imports for
  everything else, so the dependencies stay visible.
- Inside a constructor, use `gioc.Resolve[T]` and return its error. Use
  `gioc.MustResolve[T]` or `deps.Require(…)` only where a panic is
  acceptable.
- `deps` holds exactly the injected dependencies, in the order of
  `Injects`.
- Return errors from constructors instead of panicking. `Run` wraps them as
  `gioc: create <token>: <err>`, and `errors.Is` still matches your error.

## 7. Errors

Every gioc error wraps an exported sentinel. Match with `errors.Is`, never
with message text:

```go
if err := container.Run(); err != nil {
	if cycle, ok := errors.AsType[*gioc.CircularInjectionError](err); ok {
		return fmt.Errorf("dependency cycle %v: %w", cycle.Tokens, err)
	}
	return err
}
```

| Sentinel | Meaning |
| --- | --- |
| `ErrMissingDependency` | An injected token isn't visible from the provider's module (see §3). |
| `ErrCircularModule`, `ErrCircularDependency` | A cycle; the `*CircularInjectionError` lists it, first token equal to last. |
| `ErrDuplicateModule`, `ErrDuplicateProvider`, `ErrProviderAlreadyAssigned` | Something was registered twice (see §4). |
| `ErrNilModule`, `ErrNilProvider`, `ErrNilInjection` | A nil value was registered, or a provider returned a nil `*Injection`. |
| `ErrMissingConstructor` | A `Factory` has no `Constructor`. |
| `ErrContainerNotReady`, `ErrRegistrationClosed`, `ErrUnknownModule` | Wrong lifecycle order, or a module the container doesn't know. |
| `ErrProviderNotFound` | `Resolve`/`Get` found no provider for the token. |
| `ErrMissingInjection`, `ErrInvalidInjectionType` | A constructor resolved a token it didn't inject, or with the wrong type. |
| `ErrInvalidTokenType` | Panic from deriving a token for an unsupported type. |

## 8. Testing wired code

- Unit-test a constructor directly by passing a hand-built
  `gioc.Injections{{Token: database.PoolToken, Instance: fakePool}}`.
- To test the wiring, build a fresh container per test with real modules,
  or replace a dependency with a fake module that provides the **same
  token**. Call `Run` and assert on `errors.Is`.
- Containers are cheap, and singletons are per container, so don't share a
  container between tests.

## 9. Custom providers

`IProvider` has five methods: `Token`, `Injections`, `Create`, `Exportable`
and `Scope`. An implementation must:

- be a pointer type, because providers are map keys and non-comparable
  values panic;
- return stable values from `Token`, `Injections`, `Exportable` and `Scope`;
- return a non-nil `*Injection` from `Create`.

The container caches `Singleton` results, so `Create` may build a new value
on every call.

## 10. Checklist before finishing

- [ ] Every token comes from one declaration; derived tokens use the
      provider's exact type (`*T` versus `T`).
- [ ] Every provider used by another module, or through a global module, is
      exported.
- [ ] Each module is constructed once per container and passed to its
      importers.
- [ ] Every factory has a `Constructor`, and its `Injects` match what the
      constructor resolves.
- [ ] Nothing changes modules after `Run`, and no constructor calls `Run`.
- [ ] Errors from `Run` are returned or wrapped with `%w`, and matched with
      `errors.Is`.
