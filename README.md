<div align="center">
    <pre style="background: none;">
   █████████  █████    ███████      █████████    
  ███░░░░░███░░███   ███░░░░░███   ███░░░░░███   
 ███     ░░░  ░███  ███     ░░███ ███     ░░░    
░███          ░███ ░███      ░███░███            
░███    █████ ░███ ░███      ░███░███            
░░███  ░░███  ░███ ░░███     ███ ░░███     ███   
 ░░█████████  █████ ░░░███████░   ░░█████████    
  ░░░░░░░░░  ░░░░░    ░░░░░░░      ░░░░░░░░░     
    </pre>
</div>

<div align="center">
    <h3>A lightweight, type-safe inversion-of-control container for Go.</h3>
</div>

gioc organises dependencies into **modules**, resolves the full dependency graph at startup, and wires every provider in topological order — catching circular dependencies before your application runs.

```
go get github.com/0x626f/gioc
```

Releases are tagged with semantic versioning; before v1, a minor version may
break the API. Pin a release tag (see the repository tags) with:

```bash
go get github.com/0x626f/gioc@vX.Y.Z
```

---

## Concepts

| Concept | Description |
|---|---|
| **Token** | A string that uniquely identifies a provider within a module. Derived automatically from the package-qualified type or set explicitly. |
| **Provider** | Describes how to create one dependency — either a pre-built value (`ValueProvider`) or a constructor function (`FactoryProvider`). |
| **Module** | Groups related providers. A module can import other modules to access their providers. |
| **Container** | Holds all modules, validates the graph, and creates every singleton on `Run`. |
| **Scope** | `Singleton` (one shared instance per container) or `Prototype` (new instance per consumer). |

---

## Quick start

```go
package main

import (
    "fmt"

    "github.com/0x626f/gioc"
)

type Config struct{ DSN string }
type DB     struct{ DSN string }
type App    struct{ DB *DB }

func main() {
    configToken := "Config"
    dbToken     := "DB"

    mod := gioc.NewModule("app")
    mod.Provide(
        gioc.ValueProvider[*Config](configToken, &Config{DSN: "postgres://localhost/mydb"}, false),

        gioc.FactoryProvider[*DB](dbToken, gioc.Factory[*DB]{
            Injects:    gioc.Inject(configToken),
            ValueScope: gioc.Singleton,
            Constructor: func(deps gioc.Injections) (*DB, error) {
                cfg, err := gioc.Resolve[*Config](configToken, deps)
                if err != nil {
                    return nil, err
                }
                return &DB{DSN: cfg.DSN}, nil
            },
        }, false),

        gioc.FactoryProvider[*App]("", gioc.Factory[*App]{
            Injects:    gioc.Inject(dbToken),
            ValueScope: gioc.Singleton,
            Constructor: func(deps gioc.Injections) (*App, error) {
                db, err := gioc.Resolve[*DB](dbToken, deps)
                if err != nil {
                    return nil, err
                }
                return &App{DB: db}, nil
            },
        }, false),
    )

    c := gioc.NewContainer()
    c.AddModules(mod)
    if err := c.Run(); err != nil {
        panic(err)
    }

    app, err := gioc.Get[*App](c, gioc.CreateToken[*App](), mod)
    if err != nil {
        panic(err)
    }

    fmt.Println("container wired successfully", app.DB.DSN)
}
```

---

## Providers

### ValueProvider

Wraps an already-constructed value. Always `Singleton` — every consumer receives the same pointer.

```go
gioc.ValueProvider[*Config]("", &Config{DSN: "..."}, true)
//                           ^     ^                  ^
//                           |     value              exportable
//                           token (empty = derived from type)
```

### FactoryProvider

Constructs the instance with a `Constructor[T]`, a `func(gioc.Injections) (T, error)`. The constructor is required: a factory without one makes `Run` fail with `ErrMissingConstructor`. Supports both `Singleton` and `Prototype` scopes.

```go
gioc.FactoryProvider[*Service]("", gioc.Factory[*Service]{
    Injects:     gioc.Inject("Logger", "Database"),
    ValueScope:  gioc.Singleton,
    Constructor: func(deps gioc.Injections) (*Service, error) {
        log, _ := gioc.Resolve[*Logger]("Logger", deps)
        db,  _ := gioc.Resolve[*Database]("Database", deps)
        return &Service{Log: log, DB: db}, nil
    },
}, false)
```

The same factory can be built with `NewFactory`:

```go
factory := gioc.NewFactory[*Service](
    gioc.Inject("Logger", "Database"),
    gioc.Singleton,
    func(deps gioc.Injections) (*Service, error) {
        log, _ := gioc.Resolve[*Logger]("Logger", deps)
        db,  _ := gioc.Resolve[*Database]("Database", deps)
        return &Service{Log: log, DB: db}, nil
    },
)
```

### Token auto-derivation

When the token argument is an empty string, it is derived from the type with
`CreateToken`. The token is package-qualified, so same-named types in different
packages don't collide, and `T` and `*T` get distinct tokens. `T` must be a named
struct or a pointer to one:

```go
gioc.CreateToken[*MyService]() // → "*example.com/app.MyService"
gioc.CreateToken[MyService]()  // → "example.com/app.MyService"
```

Resolve a derived token with the same type the provider was declared with:
`ValueProvider[*Logger]("", …)` is found by `CreateToken[*Logger]()`.

A module accepts each token once: providing a second provider with the same
token, or one provider in two modules, makes `Run` fail.

---

## Modules

```go
infraMod := gioc.NewModule("infra")
infraMod.Provide(
    gioc.ValueProvider[*Logger]("", &Logger{}, true), // exported
)

appMod := gioc.NewModule("app")
appMod.Import(infraMod)   // providers of infraMod are visible here
appMod.Provide(
    gioc.FactoryProvider[*Service]("", gioc.Factory[*Service]{
        Injects: gioc.Inject(gioc.CreateToken[*Logger]()),
        Constructor: func(deps gioc.Injections) (*Service, error) {
            log, _ := gioc.Resolve[*Logger](gioc.CreateToken[*Logger](), deps)
            return &Service{Log: log}, nil
        },
    }, false),
)
```

### Global modules

Mark a module as global to make its **exported** providers available to every other module in the container — no explicit `Import` call needed. Non-exported providers stay visible only inside the global module, and a global module does not pass on the providers of its own imports.

```go
sharedMod := gioc.NewModule("shared").Global()
sharedMod.Provide(gioc.ValueProvider[*Logger]("", &Logger{}, true)) // exported

appMod := gioc.NewModule("app") // no Import(sharedMod) required
appMod.Provide(gioc.FactoryProvider[*Service]("", gioc.Factory[*Service]{
    Injects: gioc.Inject(gioc.CreateToken[*Logger]()),
    Constructor: func(deps gioc.Injections) (*Service, error) {
        log, _ := gioc.Resolve[*Logger](gioc.CreateToken[*Logger](), deps)
        return &Service{Log: log}, nil
    },
}, false))

c := gioc.NewContainer()
c.AddModules(sharedMod, appMod) // sharedMod's Logger is injected into appMod automatically
c.Run()
```

Lookup order for a module is: its own providers, then the exported providers of its direct imports, then the exported providers of each global module. A dependency is always created before the providers that inject it.

### Chaining

`NewModule`, `Global`, `Import`, and `Provide` all return `*Module`, so they can be chained:

```go
gioc.NewModule("app").
    Import(infraMod).
    Provide(providerA, providerB)
```

---

## Resolving dependencies in constructors

### Resolve — find by token in Injections

```go
Constructor: func(deps gioc.Injections) (*Service, error) {
    db, err := gioc.Resolve[*Database]("Database", deps)
    if err != nil {
        return nil, err
    }
    return &Service{DB: db}, nil
},
```

Use `MustResolve` when a missing or incorrectly typed dependency should panic:

```go
Constructor: func(deps gioc.Injections) (*Service, error) {
    db := gioc.MustResolve[*Database]("Database", deps)
    return &Service{DB: db}, nil
},
```

### Container.Resolve — fetch an Injection after Run

Singleton providers return the instance created during `Run`; prototype providers create a fresh instance for each call and are never created by `Run` itself. The modules passed must be registered with the container (directly or through imports). During `Run`, or after a failed `Run`, `Resolve` returns `ErrContainerNotReady`, wrapping the failure when there is one.

### Lifecycle rules

- Build every module and register it with `AddModules` before calling `Run`; `AddModules` after `Run` has started returns `ErrRegistrationClosed`.
- Don't change modules (`Provide`, `Import`, `Global`) after `Run`.
- Constructors must not call `Run`. They may call `Resolve`/`Get`, which return `ErrContainerNotReady` during `Run`.
- After a successful `Run`, `Resolve` and `Get` are safe for concurrent use.

```go
inj, err := c.Resolve("Database", appMod)
if err != nil {
    return err
}
_ = inj
```

### Get — fetch and unwrap after Run

`Get` combines `Container.Resolve` with type assertion when callers want a typed value directly. If no module context is provided, it searches the container's root modules in registration order.

```go
db, err := gioc.Get[*Database](c, "Database", appMod)
if err != nil {
    return err
}
```

### Require — panic-guard at the top of a constructor

```go
Constructor: func(deps gioc.Injections) (*Service, error) {
    deps.Require("Logger", "Database") // panics if either is missing
    ...
},
```

`Injections` also exposes methods for non-generic lookup:

```go
instance, err := deps.Resolve("Logger")
required := deps.MustResolve("Database")
```

---

## Scopes

```go
// Singleton — one instance per container, shared across all consumers
gioc.Factory[*Pool]{ValueScope: gioc.Singleton, Constructor: ...}

// Prototype — new instance created for every consumer; Run doesn't create one
gioc.Factory[*Request]{ValueScope: gioc.Prototype, Constructor: ...}
```

---

## Error handling

Every error wraps a sentinel, so match with `errors.Is`. Constructor errors are
wrapped with the provider token and keep their identity.

```go
if err := c.Run(); err != nil {
    switch {
    case errors.Is(err, gioc.ErrCircularDependency), errors.Is(err, gioc.ErrCircularModule):
        cycle, _ := errors.AsType[*gioc.CircularInjectionError](err)
        log.Fatalf("cycle detected: %v", cycle.Tokens)
    case errors.Is(err, gioc.ErrMissingDependency):
        log.Fatalf("missing dependency: %v", err)
    }
}
```

| Error | Cause |
|---|---|
| `ErrCircularModule`, `ErrCircularDependency` | A cycle in the module import graph or the provider dependency graph. The error is a `*CircularInjectionError` whose `Tokens` start and end with the same node. |
| `ErrMissingDependency` | A provider injects a token that isn't visible from its module. |
| `ErrDuplicateModule`, `ErrDuplicateProvider`, `ErrProviderAlreadyAssigned` | A module token, a provider token within a module, or a provider instance is registered twice. |
| `ErrNilModule`, `ErrNilProvider`, `ErrNilInjection` | A nil module or provider (including a typed nil pointer) was registered, or a provider created a nil `*Injection`. |
| `ErrMissingConstructor` | A `Factory` has no `Constructor`; reported by `Run`. |
| `ErrContainerNotReady`, `ErrRegistrationClosed`, `ErrUnknownModule` | `Resolve` before a successful `Run`, `AddModules` after `Run`, or `Resolve` with a module the container doesn't know. |
| `ErrProviderNotFound` | `Resolve` found no provider for the token. |
| `ErrMissingInjection`, `ErrInvalidInjectionType` | A constructor resolved a token that isn't in its `Injections`, or with the wrong type. |
| `ErrInvalidTokenType` | `CreateToken`, or `ValueProvider`/`FactoryProvider` with an empty token, panics for a type that isn't a named struct or a pointer to one. |

---

## Custom providers

Anything implementing `IProvider` can be registered. The container uses providers as map keys, so implement it on a pointer type, and keep `Token`, `Injections`, `Exportable` and `Scope` stable for the provider's lifetime. The container caches `Singleton` results itself, so `Create` need not.

---

## Full wiring example

```go
type AppConfig struct{ DSN string }
type DBPool   struct{ DSN string }
type UserRepo struct{ Pool *DBPool }
type UserSvc  struct{ Repo *UserRepo }

const (
    tokenConfig  = "AppConfig"
    tokenPool    = "DBPool"
    tokenRepo    = "UserRepo"
    tokenSvc     = "UserSvc"
)

// infrastructure module — global, AppConfig is visible to all modules automatically
infraMod := gioc.NewModule("infra").Global()
infraMod.Provide(
    gioc.ValueProvider[*AppConfig](tokenConfig, &AppConfig{DSN: "postgres://prod"}, true),
)

// services module — no Import needed; AppConfig comes from the global infra module
svcMod := gioc.NewModule("services")
svcMod.Provide(
    gioc.FactoryProvider[*DBPool](tokenPool, gioc.Factory[*DBPool]{
        Injects:    gioc.Inject(tokenConfig),
        ValueScope: gioc.Singleton,
        Constructor: func(deps gioc.Injections) (*DBPool, error) {
            cfg, _ := gioc.Resolve[*AppConfig](tokenConfig, deps)
            return &DBPool{DSN: cfg.DSN}, nil
        },
    }, true),
    gioc.FactoryProvider[*UserRepo](tokenRepo, gioc.Factory[*UserRepo]{
        Injects:    gioc.Inject(tokenPool),
        ValueScope: gioc.Singleton,
        Constructor: func(deps gioc.Injections) (*UserRepo, error) {
            pool, _ := gioc.Resolve[*DBPool](tokenPool, deps)
            return &UserRepo{Pool: pool}, nil
        },
    }, true),
    gioc.FactoryProvider[*UserSvc](tokenSvc, gioc.Factory[*UserSvc]{
        Injects:    gioc.Inject(tokenRepo),
        ValueScope: gioc.Singleton,
        Constructor: func(deps gioc.Injections) (*UserSvc, error) {
            repo, _ := gioc.Resolve[*UserRepo](tokenRepo, deps)
            return &UserSvc{Repo: repo}, nil
        },
    }, true),
)

c := gioc.NewContainer()
c.AddModules(infraMod, svcMod)
if err := c.Run(); err != nil {
    log.Fatal(err)
}
```

## Package Layout

```text
github.com/0x626f/gioc
├── gioc.container.go  # Container, NewContainer, Get
├── gioc.errors.go  # CircularInjectionError and error constructors
├── gioc.graph.go  # depth-first graph walk with cycle detection
├── gioc.injection.go  # Injection, Injections, Inject, Resolve, …
├── gioc.module.go  # Module, NewModule
├── gioc.provider.go  # IProvider, ValueProviderInjection, ValueProvider, Factory, …
├── gioc.token.go  # CreateToken
└── gioc.types.go  # Token, Tokenized, Scope, sentinel errors
```

Tests mirror their production filenames (`<file>_test.go`); shared fakes live in
`gioc.fixtures_test.go`. Agents follow [AGENTS.md](AGENTS.md).
