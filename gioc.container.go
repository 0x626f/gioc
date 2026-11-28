package gioc

import (
	"sync"
	"sync/atomic"
)

// Container owns modules and resolves provider dependencies.
//
// Register every module with AddModules, then call Run once. Run validates the
// whole graph and creates every Singleton. Modules and providers must not be
// changed after Run, and constructors must not call AddModules or Run. After a
// successful Run, Resolve and Get are safe for concurrent use, including from
// constructors.
type Container struct {
	run func() error

	mu      sync.Mutex
	modules []*Module
	closed  bool

	done   atomic.Bool
	runErr error

	// Written only by Run; read-only once done is set.
	byToken   map[Token]*Module
	loaded    []*Module
	globals   []*Module
	owners    map[IProvider]*Module
	instances map[IProvider]*Injection
}

// NewContainer returns an empty Container. The zero Container is not usable.
func NewContainer() *Container {
	container := &Container{}
	container.run = sync.OnceValue(container.build)
	return container
}

// AddModules registers root modules before Run.
func (container *Container) AddModules(modules ...*Module) error {
	container.mu.Lock()
	defer container.mu.Unlock()

	if container.closed {
		return ErrRegistrationClosed
	}

	container.modules = append(container.modules, modules...)
	return nil
}

// Run validates modules and providers and creates every Singleton. It runs
// once; later calls return the first result. Prototype constructors are not
// called by Run.
func (container *Container) Run() error {
	return container.run()
}

func (container *Container) build() error {
	container.mu.Lock()
	container.closed = true
	container.mu.Unlock()

	container.runErr = container.load()
	container.done.Store(true)
	return container.runErr
}

func (container *Container) load() error {
	container.byToken = make(map[Token]*Module)
	container.owners = make(map[IProvider]*Module)
	container.instances = make(map[IProvider]*Injection)

	if err := container.loadModules(); err != nil {
		return err
	}

	var providers []IProvider
	for _, module := range container.loaded {
		providers = append(providers, module.providers...)
	}

	err := walk(providers, walker[IProvider]{
		neighbors: container.dependencies,
		cycle:     circularDependency,
	})
	if err != nil {
		return err
	}

	for _, provider := range providers {
		if provider.Scope() != Singleton {
			continue
		}
		if _, err := container.create(provider); err != nil {
			return err
		}
	}
	return nil
}

// loadModules validates every module reachable from the roots and records
// them in dependency order, with their globals and provider owners.
func (container *Container) loadModules() error {
	register := func(module *Module) error {
		if module == nil {
			return ErrNilModule
		}
		if module.err != nil {
			return module.err
		}
		if existing, ok := container.byToken[module.token]; ok && existing != module {
			return duplicateModule(module.token)
		}
		container.byToken[module.token] = module
		return nil
	}

	for _, module := range container.modules {
		if err := register(module); err != nil {
			return err
		}
	}

	return walk(container.modules, walker[*Module]{
		neighbors: func(module *Module) ([]*Module, error) {
			for _, imported := range module.imports {
				if err := register(imported); err != nil {
					return nil, err
				}
			}
			return module.imports, nil
		},
		visited: func(module *Module) error {
			for _, provider := range module.providers {
				if owner, ok := container.owners[provider]; ok {
					return providerAlreadyAssigned(provider.Token(), owner, module)
				}
				container.owners[provider] = module
			}

			container.loaded = append(container.loaded, module)
			if module.global {
				container.globals = append(container.globals, module)
			}
			return nil
		},
		cycle: circularModule,
	})
}

// dependencies returns the providers that satisfy provider's injections.
func (container *Container) dependencies(provider IProvider) ([]IProvider, error) {
	owner := container.owners[provider]
	tokens := provider.Injections()

	dependencies := make([]IProvider, 0, len(tokens))
	for _, token := range tokens {
		dependency := container.lookup(owner, token)
		if dependency == nil {
			return nil, missingDependency(owner, provider, token)
		}
		dependencies = append(dependencies, dependency)
	}
	return dependencies, nil
}

// Resolve returns token from the given modules, or from the root modules when
// none are given, after a successful Run.
func (container *Container) Resolve(token Token, modules ...*Module) (*Injection, error) {
	if !container.done.Load() {
		return nil, ErrContainerNotReady
	}
	if container.runErr != nil {
		return nil, runFailed(container.runErr)
	}

	if len(modules) == 0 {
		modules = container.modules
	}

	for _, module := range modules {
		if module == nil {
			return nil, ErrNilModule
		}
		if container.byToken[module.token] != module {
			return nil, unknownModule(module.token)
		}

		if provider := container.lookup(module, token); provider != nil {
			return container.create(provider)
		}
	}

	return nil, providerNotFound(token, modules)
}

// Get resolves token from the container as T.
func Get[T any](container *Container, token Token, modules ...*Module) (T, error) {
	injection, err := container.Resolve(token, modules...)
	if err != nil {
		var zero T
		return zero, err
	}
	return resolveInstance[T](injection.Token, injection.Instance)
}

// lookup resolves a token for the given module: its own providers and the
// exported providers of its direct imports first, then the exported providers
// of each other global module in dependency order. A global module does not
// pass on its imports.
func (container *Container) lookup(module *Module, token Token) IProvider {
	if provider := module.lookup(token); provider != nil {
		return provider
	}

	for _, global := range container.globals {
		if global == module {
			continue
		}
		if provider := global.exported(token); provider != nil {
			return provider
		}
	}
	return nil
}

// create builds provider from its dependencies, reusing cached singletons.
// Run validates the graph first, so every dependency exists and is acyclic,
// and every Singleton is cached before Run returns.
func (container *Container) create(provider IProvider) (*Injection, error) {
	if provider.Scope() == Singleton {
		if built, ok := container.instances[provider]; ok {
			return built, nil
		}
	}

	dependencies, err := container.dependencies(provider)
	if err != nil {
		return nil, err
	}

	injections := make(Injections, 0, len(dependencies))
	for _, dependency := range dependencies {
		built, err := container.create(dependency)
		if err != nil {
			return nil, err
		}
		injections = append(injections, built)
	}

	built, err := provider.Create(injections)
	if err != nil {
		return nil, constructionFailed(provider.Token(), err)
	}
	if built == nil {
		return nil, nilInjectionFrom(provider.Token())
	}

	if provider.Scope() == Singleton {
		container.instances[provider] = built
	}
	return built, nil
}
