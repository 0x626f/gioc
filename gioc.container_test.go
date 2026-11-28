package gioc

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestContainerSimpleObjectProviders(t *testing.T) {
	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(
		ValueProvider[*Logger]("", &Logger{Prefix: "app"}, false),
		ValueProvider[*Database]("", &Database{DSN: "pg"}, false),
	)
	c.AddModules(mod)
	mustRun(t, c)
}

func TestContainerEmptyModule(t *testing.T) {
	c := NewContainer()
	c.AddModules(NewModule("empty"))
	mustRun(t, c)
}

func TestContainerNoModules(t *testing.T) {
	c := NewContainer()
	mustRun(t, c)
}

func TestContainerRunCanBeCalledTwice(t *testing.T) {
	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "app"}, false))
	c.AddModules(mod)

	mustRun(t, c)
	mustRun(t, c)
}

func TestContainerAddModulesAfterRunReturnsErrorAndDoesNotRegister(t *testing.T) {
	c := NewContainer()
	first := NewModule("first")
	first.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "first"}, false))
	c.AddModules(first)
	mustRun(t, c)

	second := NewModule("second")
	second.Provide(ValueProvider[*Database]("", &Database{DSN: "late"}, false))
	expectError(t, c.AddModules(second), ErrRegistrationClosed)

	_, err := c.Resolve(CreateToken[*Database]())
	expectError(t, err, ErrProviderNotFound)
	_, err = c.Resolve(CreateToken[*Database](), second)
	expectError(t, err, ErrUnknownModule)
}

func TestContainerRunFailureIsReturnedOnSubsequentRun(t *testing.T) {
	mod := NewModule("app")
	mod.Provide(FactoryProvider[*UserService]("", Factory[*UserService]{
		Injects: Inject("missing"),
		Constructor: func(deps Injections) (*UserService, error) {
			return &UserService{}, nil
		},
	}, false))

	c := NewContainer()
	c.AddModules(mod)

	firstErr := c.Run()
	if firstErr == nil {
		t.Fatal("expected first Run to fail")
	}
	secondErr := c.Run()
	if secondErr == nil {
		t.Fatal("expected second Run to return the stored failure")
	}
	expectError(t, firstErr, ErrMissingDependency)
	if secondErr != firstErr {
		t.Fatalf("expected same failure on second Run, got %v then %v", firstErr, secondErr)
	}
}

func TestContainerMultipleModulesNoImport(t *testing.T) {
	c := NewContainer()
	a := NewModule("a")
	a.Provide(ValueProvider[*Logger]("", &Logger{}, false))
	b := NewModule("b")
	b.Provide(ValueProvider[*Database]("", &Database{}, false))
	c.AddModules(a, b)
	mustRun(t, c)
}

func TestContainerDuplicateModuleTokensReturnError(t *testing.T) {
	first := NewModule("app")
	first.Provide(ValueProvider[*Logger]("", &Logger{}, false))

	second := NewModule("app")
	second.Provide(ValueProvider[*Database]("", &Database{}, false))

	c := NewContainer()
	c.AddModules(first, second)

	expectError(t, c.Run(), ErrDuplicateModule)
}

func TestContainerDuplicateImportedModuleTokensReturnError(t *testing.T) {
	sharedA := NewModule("shared")
	sharedB := NewModule("shared")

	app := NewModule("app")
	app.Import(sharedA, sharedB)

	c := NewContainer()
	c.AddModules(app)

	expectError(t, c.Run(), ErrDuplicateModule)
}

func TestContainerImportedModuleInitializedOnce(t *testing.T) {
	calls := 0

	infra := NewModule("infra")
	infra.Provide(FactoryProvider[*Logger]("", Factory[*Logger]{
		ValueScope: Singleton,
		Constructor: func(deps Injections) (*Logger, error) {
			calls++
			return &Logger{Prefix: "infra"}, nil
		},
	}, true))

	app := NewModule("app")
	app.Import(infra)

	c := NewContainer()
	c.AddModules(infra, app)
	mustRun(t, c)

	if calls != 1 {
		t.Fatalf("imported module should be initialized once, got %d calls", calls)
	}
}

func TestContainerGlobalModuleLookup(t *testing.T) {
	c := NewContainer()

	global := NewModule("global")
	global.Global()
	global.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "g"}, true))

	app := NewModule("app")
	app.Provide(ValueProvider[*Database]("", &Database{DSN: "pg"}, false))

	c.AddModules(global, app)
	mustRun(t, c)

	found := c.lookup(app, CreateToken[*Logger]())
	if found == nil {
		t.Fatal("should find global provider from app module context")
	}
}

func TestContainerGlobalModuleResolvesItsOwnProviders(t *testing.T) {
	c := NewContainer()

	global := NewModule("shared")
	global.Global()
	global.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "g"}, true))

	c.AddModules(global)
	mustRun(t, c)

	found := c.lookup(global, CreateToken[*Logger]())
	if found == nil {
		t.Fatal("global module should still resolve its own providers")
	}
}

func TestContainerLookupPrefersOwnOverGlobal(t *testing.T) {
	c := NewContainer()

	global := NewModule("global")
	global.Global()
	global.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "global"}, true))

	app := NewModule("app")
	app.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "local"}, false))

	c.AddModules(global, app)
	mustRun(t, c)

	found := c.lookup(app, CreateToken[*Logger]())
	if found == nil {
		t.Fatal("should find provider")
	}
	inj, _ := found.Create(nil)
	log := inj.Instance.(*Logger)
	if log.Prefix != "local" {
		t.Fatalf("own module should take priority over global, got %s", log.Prefix)
	}
}

func TestContainerLookupMissing(t *testing.T) {
	c := NewContainer()
	mod := NewModule("app")
	c.AddModules(mod)
	mustRun(t, c)

	found := c.lookup(mod, "does-not-exist")
	if found != nil {
		t.Fatal("should return nil for unknown token")
	}
}

func TestContainerResolveAfterRun(t *testing.T) {
	logToken := CreateToken[*Logger]()

	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "resolved"}, false))
	c.AddModules(mod)
	mustRun(t, c)

	inj, err := c.Resolve(logToken, mod)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	log, err := resolveInstance[*Logger](inj.Token, inj.Instance)
	if err != nil {
		t.Fatalf("unexpected resolve error: %v", err)
	}
	if log.Prefix != "resolved" {
		t.Fatalf("expected resolved, got %s", log.Prefix)
	}
}

func TestContainerResolveWithoutModulesSearchesRootModules(t *testing.T) {
	logToken := CreateToken[*Logger]()

	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "root"}, false))
	c.AddModules(mod)
	mustRun(t, c)

	inj, err := c.Resolve(logToken)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	log, err := resolveInstance[*Logger](inj.Token, inj.Instance)
	if err != nil {
		t.Fatalf("unexpected resolve error: %v", err)
	}
	if log.Prefix != "root" {
		t.Fatalf("expected root, got %s", log.Prefix)
	}
}

func TestContainerResolveUsesFirstMatchingModule(t *testing.T) {
	logToken := CreateToken[*Logger]()

	first := NewModule("first")
	first.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "first"}, false))

	second := NewModule("second")
	second.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "second"}, false))

	c := NewContainer()
	c.AddModules(first, second)
	mustRun(t, c)

	inj, err := c.Resolve(logToken, second, first)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	log, err := resolveInstance[*Logger](inj.Token, inj.Instance)
	if err != nil {
		t.Fatalf("unexpected resolve error: %v", err)
	}
	if log.Prefix != "second" {
		t.Fatalf("expected second module to win, got %s", log.Prefix)
	}
}

func TestContainerResolveReturnsCreatedInstanceAfterRun(t *testing.T) {
	logToken := CreateToken[*Logger]()
	calls := 0

	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(FactoryProvider[*Logger]("", Factory[*Logger]{
		Constructor: func(deps Injections) (*Logger, error) {
			calls++
			return &Logger{Prefix: "created"}, nil
		},
	}, false))
	c.AddModules(mod)
	mustRun(t, c)

	if calls != 1 {
		t.Fatalf("expected factory to run once during Run, got %d", calls)
	}

	first, err := c.Resolve(logToken, mod)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	second, err := c.Resolve(logToken, mod)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if first != second {
		t.Fatal("Resolve should return the cached Injection created during Run")
	}
	if calls != 1 {
		t.Fatalf("Resolve should not recreate the factory instance, got %d calls", calls)
	}
}

func TestContainerResolveValueProviderUsesContainerSingletonCache(t *testing.T) {
	logToken := CreateToken[*Logger]()

	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "cached"}, false))
	c.AddModules(mod)
	mustRun(t, c)

	first, err := c.Resolve(logToken, mod)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	second, err := c.Resolve(logToken, mod)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if first != second {
		t.Fatal("singleton ValueProvider should return the cached Injection wrapper")
	}
}

func TestContainerResolveCustomSingletonUsesContainerCache(t *testing.T) {
	provider := &nonCachingSingletonProvider{token: "CustomSingleton"}
	mod := NewModule("app")
	mod.Provide(provider)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	first, err := c.Resolve(provider.Token(), mod)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	second, err := c.Resolve(provider.Token(), mod)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if first != second {
		t.Fatal("container should enforce singleton identity for custom providers")
	}
	if provider.Calls() != 1 {
		t.Fatalf("custom singleton Create should be called once, got %d", provider.Calls())
	}
}

func TestContainerResolveSingletonIsConcurrentSafe(t *testing.T) {
	logToken := CreateToken[*Logger]()
	calls := 0
	var callsMu sync.Mutex

	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(FactoryProvider[*Logger]("", Factory[*Logger]{
		ValueScope: Singleton,
		Constructor: func(deps Injections) (*Logger, error) {
			callsMu.Lock()
			defer callsMu.Unlock()

			calls++
			return &Logger{Prefix: "created"}, nil
		},
	}, false))
	c.AddModules(mod)
	mustRun(t, c)

	const workers = 32
	var wg sync.WaitGroup
	results := make([]*Injection, workers)
	errs := make([]error, workers)

	for i := range workers {
		wg.Go(func() {
			results[i], errs[i] = c.Resolve(logToken, mod)
		})
	}
	wg.Wait()

	for _, err := range errs {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	for i := 1; i < workers; i++ {
		if results[i] != results[0] {
			t.Fatal("all concurrent singleton Resolve calls should return the same Injection")
		}
	}

	callsMu.Lock()
	defer callsMu.Unlock()
	if calls != 1 {
		t.Fatalf("factory should be called once, got %d", calls)
	}
}

func TestContainerResolvePrototypeCreatesNewInstance(t *testing.T) {
	logToken := CreateToken[*Logger]()
	calls := 0

	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(FactoryProvider[*Logger]("", Factory[*Logger]{
		ValueScope: Prototype,
		Constructor: func(deps Injections) (*Logger, error) {
			calls++
			return &Logger{Prefix: "created"}, nil
		},
	}, false))
	c.AddModules(mod)
	mustRun(t, c)

	if calls != 0 {
		t.Fatalf("Run should not call prototype constructors, got %d calls", calls)
	}

	first, err := c.Resolve(logToken, mod)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	second, err := c.Resolve(logToken, mod)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if first == second {
		t.Fatal("prototype Resolve should return a fresh Injection")
	}
	if calls != 2 {
		t.Fatalf("expected prototype factory to run during each Resolve, got %d calls", calls)
	}
}

func TestContainerResolveNilModuleReturnsError(t *testing.T) {
	c := NewContainer()
	mustRun(t, c)

	_, err := c.Resolve("Logger", nil)
	expectError(t, err, ErrNilModule)
}

func TestContainerResolveMissingTokenNamesSearchedModules(t *testing.T) {
	c := NewContainer()
	c.AddModules(NewModule("first"), NewModule("second"))
	mustRun(t, c)

	_, err := c.Resolve("Logger")
	expectError(t, err, ErrProviderNotFound)
	if !strings.Contains(err.Error(), "[first second]") {
		t.Fatalf("expected searched modules in error, got %q", err)
	}
}

func TestGetHappyPath(t *testing.T) {
	logToken := CreateToken[*Logger]()

	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "typed"}, false))
	c.AddModules(mod)
	mustRun(t, c)

	log, err := Get[*Logger](c, logToken, mod)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if log.Prefix != "typed" {
		t.Fatalf("expected typed, got %s", log.Prefix)
	}
}

func TestGetWithoutModulesSearchesRootModules(t *testing.T) {
	logToken := CreateToken[*Logger]()

	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "root"}, false))
	c.AddModules(mod)
	mustRun(t, c)

	log, err := Get[*Logger](c, logToken)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if log.Prefix != "root" {
		t.Fatalf("expected root, got %s", log.Prefix)
	}
}

func TestGetResolveError(t *testing.T) {
	c := NewContainer()

	_, err := Get[*Logger](c, "Logger")
	expectError(t, err, ErrContainerNotReady)
}

func TestGetWrongType(t *testing.T) {
	logToken := CreateToken[*Logger]()

	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(ValueProvider[string](logToken, "not-a-logger", false))
	c.AddModules(mod)
	mustRun(t, c)

	_, err := Get[*Logger](c, logToken, mod)
	expectError(t, err, ErrInvalidInjectionType)
}

func TestContainerFactoryProviderNoDeps(t *testing.T) {
	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(FactoryProvider[*Logger]("", Factory[*Logger]{
		Constructor: func(deps Injections) (*Logger, error) {
			return &Logger{Prefix: "factory"}, nil
		},
	}, false))
	c.AddModules(mod)
	mustRun(t, c)
}

func TestContainerFactoryWithSingleDep(t *testing.T) {
	logToken := CreateToken[*Logger]()

	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(
		ValueProvider[*Logger]("", &Logger{Prefix: "injected"}, false),
		FactoryProvider[*UserService]("", Factory[*UserService]{
			Injects: Inject(logToken),
			Constructor: func(deps Injections) (*UserService, error) {
				log, err := Resolve[*Logger](logToken, deps)
				if err != nil {
					return nil, err
				}
				return &UserService{Log: log}, nil
			},
		}, false),
	)
	c.AddModules(mod)
	mustRun(t, c)
}

func TestContainerFactoryWithMultipleDeps(t *testing.T) {
	logToken := CreateToken[*Logger]()
	dbToken := CreateToken[*Database]()

	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(
		ValueProvider[*Logger]("", &Logger{Prefix: "test"}, false),
		ValueProvider[*Database]("", &Database{DSN: "pg"}, false),
		FactoryProvider[*UserService]("", Factory[*UserService]{
			Injects: Inject(logToken, dbToken),
			Constructor: func(deps Injections) (*UserService, error) {
				log, _ := Resolve[*Logger](logToken, deps)
				db, _ := Resolve[*Database](dbToken, deps)
				return &UserService{Log: log, DB: db}, nil
			},
		}, false),
	)
	c.AddModules(mod)
	mustRun(t, c)
}

func TestContainerFactoryDependsOnFactory(t *testing.T) {
	logToken := CreateToken[*Logger]()
	dbToken := CreateToken[*Database]()
	userSvcToken := CreateToken[*UserService]()

	c := NewContainer()
	mod := NewModule("app")
	mod.Provide(
		ValueProvider[*Logger]("", &Logger{Prefix: "deep"}, false),
		ValueProvider[*Database]("", &Database{DSN: "pg"}, false),
		FactoryProvider[*UserService]("", Factory[*UserService]{
			Injects: Inject(logToken, dbToken),
			Constructor: func(deps Injections) (*UserService, error) {
				log, _ := Resolve[*Logger](logToken, deps)
				db, _ := Resolve[*Database](dbToken, deps)
				return &UserService{Log: log, DB: db}, nil
			},
		}, false),
		FactoryProvider[*OrderService]("", Factory[*OrderService]{
			Injects: Inject(userSvcToken),
			Constructor: func(deps Injections) (*OrderService, error) {
				users, _ := Resolve[*UserService](userSvcToken, deps)
				return &OrderService{Users: users}, nil
			},
		}, false),
	)
	c.AddModules(mod)
	mustRun(t, c)
}

func TestContainerCrossModuleInjection(t *testing.T) {
	logToken := CreateToken[*Logger]()

	infra := NewModule("infra")
	infra.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "infra"}, true))

	app := NewModule("app")
	app.Import(infra)
	app.Provide(FactoryProvider[*UserService]("", Factory[*UserService]{
		Injects: Inject(logToken),
		Constructor: func(deps Injections) (*UserService, error) {
			log, _ := Resolve[*Logger](logToken, deps)
			return &UserService{Log: log}, nil
		},
	}, false))

	c := NewContainer()
	c.AddModules(infra, app)
	mustRun(t, c)
}

func TestCircularModuleDependency(t *testing.T) {
	a := NewModule("A")
	b := NewModule("B")
	a.Import(b)
	b.Import(a)

	c := NewContainer()
	c.AddModules(a)
	err := c.Run()
	expectError(t, err, ErrCircularModule)
}

func TestCircularModuleDependencyThreeWay(t *testing.T) {
	a := NewModule("A")
	b := NewModule("B")
	cc := NewModule("C")
	a.Import(b)
	b.Import(cc)
	cc.Import(a)

	container := NewContainer()
	container.AddModules(a)
	err := container.Run()
	expectError(t, err, ErrCircularModule)
}

func TestCircularProviderDependencyTwoWay(t *testing.T) {
	tokenA := "ServiceA"
	tokenB := "ServiceB"

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*ServiceA](tokenA, Factory[*ServiceA]{
			Injects: Inject(tokenB),
			Constructor: func(deps Injections) (*ServiceA, error) {
				b, _ := Resolve[*ServiceB](tokenB, deps)
				return &ServiceA{B: b}, nil
			},
		}, false),
		FactoryProvider[*ServiceB](tokenB, Factory[*ServiceB]{
			Injects: Inject(tokenA),
			Constructor: func(deps Injections) (*ServiceB, error) {
				a, _ := Resolve[*ServiceA](tokenA, deps)
				return &ServiceB{A: a}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	expectError(t, err, ErrCircularDependency)
}

func TestContainerResolveBeforeRunReturnsNotReady(t *testing.T) {
	mod := NewModule("app").Provide(ValueProvider[*Logger]("", &Logger{}, false))

	c := NewContainer()
	c.AddModules(mod)

	_, err := c.Resolve(loggerToken, mod)
	expectError(t, err, ErrContainerNotReady)
}

func TestContainerResolveAfterFailedRunReturnsTheCause(t *testing.T) {
	mod := NewModule("app").Provide(FactoryProvider[*Logger]("", Factory[*Logger]{
		Constructor: func(Injections) (*Logger, error) { return nil, errSimulated },
	}, false))

	c := NewContainer()
	c.AddModules(mod)
	expectError(t, c.Run(), errSimulated)

	_, err := c.Resolve(loggerToken, mod)
	expectError(t, err, ErrContainerNotReady)
	expectError(t, err, errSimulated)
}

func TestCircularProviderDependencyThreeWay(t *testing.T) {
	tokenA := "ServiceA"
	tokenB := "ServiceB"
	tokenC := "ServiceC"

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*ServiceA](tokenA, Factory[*ServiceA]{
			Injects: Inject(tokenB),
			Constructor: func(deps Injections) (*ServiceA, error) {
				return &ServiceA{}, nil
			},
		}, false),
		FactoryProvider[*ServiceB](tokenB, Factory[*ServiceB]{
			Injects: Inject(tokenC),
			Constructor: func(deps Injections) (*ServiceB, error) {
				return &ServiceB{}, nil
			},
		}, false),
		FactoryProvider[*ServiceC](tokenC, Factory[*ServiceC]{
			Injects: Inject(tokenA),
			Constructor: func(deps Injections) (*ServiceC, error) {
				return &ServiceC{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	expectError(t, err, ErrCircularDependency)
}

func TestCircularProviderDependencySelfInjection(t *testing.T) {
	tokenA := "ServiceA"

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*ServiceA](tokenA, Factory[*ServiceA]{
			Injects: Inject(tokenA),
			Constructor: func(deps Injections) (*ServiceA, error) {
				return &ServiceA{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	expectError(t, err, ErrCircularDependency)
}

func TestCircularProviderDependencyFourWayChain(t *testing.T) {
	tokenA := "ServiceA"
	tokenB := "ServiceB"
	tokenC := "ServiceC"
	tokenD := "ServiceD"

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*ServiceA](tokenA, Factory[*ServiceA]{
			Injects: Inject(tokenB),
			Constructor: func(deps Injections) (*ServiceA, error) {
				return &ServiceA{}, nil
			},
		}, false),
		FactoryProvider[*ServiceB](tokenB, Factory[*ServiceB]{
			Injects: Inject(tokenC),
			Constructor: func(deps Injections) (*ServiceB, error) {
				return &ServiceB{}, nil
			},
		}, false),
		FactoryProvider[*ServiceC](tokenC, Factory[*ServiceC]{
			Injects: Inject(tokenD),
			Constructor: func(deps Injections) (*ServiceC, error) {
				return &ServiceC{}, nil
			},
		}, false),
		FactoryProvider[*ServiceD](tokenD, Factory[*ServiceD]{
			Injects: Inject(tokenA),
			Constructor: func(deps Injections) (*ServiceD, error) {
				return &ServiceD{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	expectError(t, err, ErrCircularDependency)
}

func TestCircularProviderDependencyPartialCycleInChain(t *testing.T) {
	tokenA := "ServiceA"
	tokenB := "ServiceB"
	tokenC := "ServiceC"

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*ServiceA](tokenA, Factory[*ServiceA]{
			Injects: Inject(tokenB),
			Constructor: func(deps Injections) (*ServiceA, error) {
				return &ServiceA{}, nil
			},
		}, false),
		FactoryProvider[*ServiceB](tokenB, Factory[*ServiceB]{
			Injects: Inject(tokenC),
			Constructor: func(deps Injections) (*ServiceB, error) {
				return &ServiceB{}, nil
			},
		}, false),
		FactoryProvider[*ServiceC](tokenC, Factory[*ServiceC]{
			Injects: Inject(tokenB),
			Constructor: func(deps Injections) (*ServiceC, error) {
				return &ServiceC{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	expectError(t, err, ErrCircularDependency)
}

func TestCircularProviderDependencyDiamondNoCycle(t *testing.T) {
	tokenA := "ServiceA"
	tokenB := "ServiceB"
	tokenC := "ServiceC"
	tokenD := "ServiceD"

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*ServiceD](tokenD, Factory[*ServiceD]{
			Constructor: func(deps Injections) (*ServiceD, error) {
				return &ServiceD{Name: "d"}, nil
			},
		}, false),
		FactoryProvider[*ServiceB](tokenB, Factory[*ServiceB]{
			Injects: Inject(tokenD),
			Constructor: func(deps Injections) (*ServiceB, error) {
				return &ServiceB{}, nil
			},
		}, false),
		FactoryProvider[*ServiceC](tokenC, Factory[*ServiceC]{
			Injects: Inject(tokenD),
			Constructor: func(deps Injections) (*ServiceC, error) {
				return &ServiceC{}, nil
			},
		}, false),
		FactoryProvider[*ServiceA](tokenA, Factory[*ServiceA]{
			Injects: Inject(tokenB, tokenC),
			Constructor: func(deps Injections) (*ServiceA, error) {
				return &ServiceA{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)
}

func TestCircularProviderDependencyDiamondWithCycle(t *testing.T) {
	tokenA := "ServiceA"
	tokenB := "ServiceB"
	tokenC := "ServiceC"
	tokenD := "ServiceD"

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*ServiceA](tokenA, Factory[*ServiceA]{
			Injects: Inject(tokenB, tokenC),
			Constructor: func(deps Injections) (*ServiceA, error) {
				return &ServiceA{}, nil
			},
		}, false),
		FactoryProvider[*ServiceB](tokenB, Factory[*ServiceB]{
			Injects: Inject(tokenD),
			Constructor: func(deps Injections) (*ServiceB, error) {
				return &ServiceB{}, nil
			},
		}, false),
		FactoryProvider[*ServiceC](tokenC, Factory[*ServiceC]{
			Injects: Inject(tokenD),
			Constructor: func(deps Injections) (*ServiceC, error) {
				return &ServiceC{}, nil
			},
		}, false),
		FactoryProvider[*ServiceD](tokenD, Factory[*ServiceD]{
			Injects: Inject(tokenA),
			Constructor: func(deps Injections) (*ServiceD, error) {
				return &ServiceD{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	expectError(t, err, ErrCircularDependency)
}

func TestCircularProviderDependencyCrossModule(t *testing.T) {
	tokenA := "ServiceA"
	tokenB := "ServiceB"

	modX := NewModule("X").Global()
	modY := NewModule("Y").Global()

	modX.Provide(FactoryProvider[*ServiceA](tokenA, Factory[*ServiceA]{
		Injects: Inject(tokenB),
		Constructor: func(deps Injections) (*ServiceA, error) {
			return &ServiceA{}, nil
		},
	}, true))

	modY.Provide(FactoryProvider[*ServiceB](tokenB, Factory[*ServiceB]{
		Injects: Inject(tokenA),
		Constructor: func(deps Injections) (*ServiceB, error) {
			return &ServiceB{}, nil
		},
	}, true))

	c := NewContainer()
	c.AddModules(modX, modY)
	err := c.Run()
	expectError(t, err, ErrCircularDependency)
}

func TestCircularProviderDependencyGlobalProviderCycle(t *testing.T) {
	tokenA := "ServiceA"
	tokenB := "ServiceB"

	global := NewModule("global")
	global.Global()
	global.Provide(
		FactoryProvider[*ServiceA](tokenA, Factory[*ServiceA]{
			Injects: Inject(tokenB),
			Constructor: func(deps Injections) (*ServiceA, error) {
				return &ServiceA{}, nil
			},
		}, true),
		FactoryProvider[*ServiceB](tokenB, Factory[*ServiceB]{
			Injects: Inject(tokenA),
			Constructor: func(deps Injections) (*ServiceB, error) {
				return &ServiceB{}, nil
			},
		}, true),
	)

	c := NewContainer()
	c.AddModules(global)
	err := c.Run()
	expectError(t, err, ErrCircularDependency)
}

func TestCircularProviderDependencyErrorContainsCyclePath(t *testing.T) {
	tokenA := "ServiceA"
	tokenB := "ServiceB"

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*ServiceA](tokenA, Factory[*ServiceA]{
			Injects: Inject(tokenB),
			Constructor: func(deps Injections) (*ServiceA, error) {
				return &ServiceA{}, nil
			},
		}, false),
		FactoryProvider[*ServiceB](tokenB, Factory[*ServiceB]{
			Injects: Inject(tokenA),
			Constructor: func(deps Injections) (*ServiceB, error) {
				return &ServiceB{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	if err == nil {
		t.Fatal("expected error")
	}
	errMsg := err.Error()
	if !strings.Contains(errMsg, tokenA) || !strings.Contains(errMsg, tokenB) {
		t.Fatalf("error should contain both %s and %s in the cycle path, got: %v", tokenA, tokenB, errMsg)
	}
}

func TestCircularProviderDependencyErrorExposesCycleTokens(t *testing.T) {
	tokenA := "ServiceA"
	tokenB := "ServiceB"

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*ServiceA](tokenA, Factory[*ServiceA]{
			Injects: Inject(tokenB),
			Constructor: func(deps Injections) (*ServiceA, error) {
				return &ServiceA{}, nil
			},
		}, false),
		FactoryProvider[*ServiceB](tokenB, Factory[*ServiceB]{
			Injects: Inject(tokenA),
			Constructor: func(deps Injections) (*ServiceB, error) {
				return &ServiceB{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	if err == nil {
		t.Fatal("expected error")
	}

	cycleErr, ok := errors.AsType[*CircularInjectionError](err)
	if !ok {
		t.Fatalf("expected CircularInjectionError, got %T", err)
	}
	if want := []Token{tokenA, tokenB, tokenA}; !slices.Equal(cycleErr.Tokens, want) {
		t.Fatalf("expected cycle %v, got %v", want, cycleErr.Tokens)
	}
}

func TestCircularProviderDependencyCycleAmidHealthyProviders(t *testing.T) {
	tokenA := "ServiceA"
	tokenB := "ServiceB"

	mod := NewModule("app")
	mod.Provide(
		ValueProvider[*Logger]("", &Logger{Prefix: "ok"}, false),
		ValueProvider[*Database]("", &Database{DSN: "pg"}, false),
		FactoryProvider[*ServiceA](tokenA, Factory[*ServiceA]{
			Injects: Inject(tokenB),
			Constructor: func(deps Injections) (*ServiceA, error) {
				return &ServiceA{}, nil
			},
		}, false),
		FactoryProvider[*ServiceB](tokenB, Factory[*ServiceB]{
			Injects: Inject(tokenA),
			Constructor: func(deps Injections) (*ServiceB, error) {
				return &ServiceB{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	expectError(t, err, ErrCircularDependency)
}

func TestSingletonSharedIdentityAcrossConsumers(t *testing.T) {
	counterToken := "Counter"

	var gotA, gotB *Counter

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*Counter](counterToken, Factory[*Counter]{
			ValueScope: Singleton,
			Constructor: func(deps Injections) (*Counter, error) {
				return &Counter{N: 0}, nil
			},
		}, false),
		FactoryProvider[*ReaderA]("", Factory[*ReaderA]{
			Injects: Inject(counterToken),
			Constructor: func(deps Injections) (*ReaderA, error) {
				c, err := Resolve[*Counter](counterToken, deps)
				if err != nil {
					return nil, err
				}
				gotA = c
				return &ReaderA{Counter: c}, nil
			},
		}, false),
		FactoryProvider[*ReaderB]("", Factory[*ReaderB]{
			Injects: Inject(counterToken),
			Constructor: func(deps Injections) (*ReaderB, error) {
				c, err := Resolve[*Counter](counterToken, deps)
				if err != nil {
					return nil, err
				}
				gotB = c
				return &ReaderB{Counter: c}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	if gotA == nil || gotB == nil {
		t.Fatal("both consumers should have received a Counter")
	}
	if gotA != gotB {
		t.Fatal("Singleton: both consumers should receive the same pointer")
	}
}

func TestSingletonStateMutationVisibleAcrossConsumers(t *testing.T) {
	counterToken := "Counter"

	var gotA, gotB *Counter

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*Counter](counterToken, Factory[*Counter]{
			ValueScope: Singleton,
			Constructor: func(deps Injections) (*Counter, error) {
				return &Counter{N: 10}, nil
			},
		}, false),
		FactoryProvider[*ReaderA]("", Factory[*ReaderA]{
			Injects: Inject(counterToken),
			Constructor: func(deps Injections) (*ReaderA, error) {
				c, _ := Resolve[*Counter](counterToken, deps)
				gotA = c
				return &ReaderA{Counter: c}, nil
			},
		}, false),
		FactoryProvider[*ReaderB]("", Factory[*ReaderB]{
			Injects: Inject(counterToken),
			Constructor: func(deps Injections) (*ReaderB, error) {
				c, _ := Resolve[*Counter](counterToken, deps)
				gotB = c
				return &ReaderB{Counter: c}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	gotA.N = 42
	if gotB.N != 42 {
		t.Fatalf("Singleton state mutation should be visible: expected 42, got %d", gotB.N)
	}
}

func TestPrototypeDifferentInstancePerConsumer(t *testing.T) {
	counterToken := "Counter"

	var gotA, gotB *Counter

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*Counter](counterToken, Factory[*Counter]{
			ValueScope: Prototype,
			Constructor: func(deps Injections) (*Counter, error) {
				return &Counter{N: 0}, nil
			},
		}, false),
		FactoryProvider[*ReaderA]("", Factory[*ReaderA]{
			Injects: Inject(counterToken),
			Constructor: func(deps Injections) (*ReaderA, error) {
				c, _ := Resolve[*Counter](counterToken, deps)
				gotA = c
				return &ReaderA{Counter: c}, nil
			},
		}, false),
		FactoryProvider[*ReaderB]("", Factory[*ReaderB]{
			Injects: Inject(counterToken),
			Constructor: func(deps Injections) (*ReaderB, error) {
				c, _ := Resolve[*Counter](counterToken, deps)
				gotB = c
				return &ReaderB{Counter: c}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	if gotA == nil || gotB == nil {
		t.Fatal("both consumers should have received a Counter")
	}
	if gotA == gotB {
		t.Fatal("Prototype: each consumer should receive a different pointer")
	}
}

func TestPrototypeMutationIsolatedBetweenConsumers(t *testing.T) {
	counterToken := "Counter"

	var gotA, gotB *Counter

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*Counter](counterToken, Factory[*Counter]{
			ValueScope: Prototype,
			Constructor: func(deps Injections) (*Counter, error) {
				return &Counter{N: 0}, nil
			},
		}, false),
		FactoryProvider[*ReaderA]("", Factory[*ReaderA]{
			Injects: Inject(counterToken),
			Constructor: func(deps Injections) (*ReaderA, error) {
				c, _ := Resolve[*Counter](counterToken, deps)
				gotA = c
				return &ReaderA{Counter: c}, nil
			},
		}, false),
		FactoryProvider[*ReaderB]("", Factory[*ReaderB]{
			Injects: Inject(counterToken),
			Constructor: func(deps Injections) (*ReaderB, error) {
				c, _ := Resolve[*Counter](counterToken, deps)
				gotB = c
				return &ReaderB{Counter: c}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	gotA.N = 99
	if gotB.N != 0 {
		t.Fatalf("Prototype mutation should be isolated: expected 0, got %d", gotB.N)
	}
}

func TestSingletonValueProviderSharedAcrossConsumers(t *testing.T) {
	counter := &Counter{N: 5}
	counterToken := "Counter"

	var gotA, gotB *Counter

	mod := NewModule("app")
	mod.Provide(
		ValueProvider[*Counter](counterToken, counter, false),
		FactoryProvider[*ReaderA]("", Factory[*ReaderA]{
			Injects: Inject(counterToken),
			Constructor: func(deps Injections) (*ReaderA, error) {
				c, _ := Resolve[*Counter](counterToken, deps)
				gotA = c
				return &ReaderA{Counter: c}, nil
			},
		}, false),
		FactoryProvider[*ReaderB]("", Factory[*ReaderB]{
			Injects: Inject(counterToken),
			Constructor: func(deps Injections) (*ReaderB, error) {
				c, _ := Resolve[*Counter](counterToken, deps)
				gotB = c
				return &ReaderB{Counter: c}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	if gotA != counter || gotB != counter {
		t.Fatal("ValueProvider should deliver the exact same pointer to all consumers")
	}
	gotA.N = 100
	if gotB.N != 100 {
		t.Fatalf("ValueProvider state should be shared: expected 100, got %d", gotB.N)
	}
}

func TestSingletonCrossModuleSharedState(t *testing.T) {
	counterToken := "Counter"
	var gotA, gotB *Counter

	infra := NewModule("infra")
	infra.Provide(FactoryProvider[*Counter](counterToken, Factory[*Counter]{
		ValueScope: Singleton,
		Constructor: func(deps Injections) (*Counter, error) {
			return &Counter{N: 0}, nil
		},
	}, true))

	modA := NewModule("modA")
	modA.Import(infra)
	modA.Provide(FactoryProvider[*ReaderA]("", Factory[*ReaderA]{
		Injects: Inject(counterToken),
		Constructor: func(deps Injections) (*ReaderA, error) {
			c, _ := Resolve[*Counter](counterToken, deps)
			gotA = c
			return &ReaderA{Counter: c}, nil
		},
	}, false))

	modB := NewModule("modB")
	modB.Import(infra)
	modB.Provide(FactoryProvider[*ReaderB]("", Factory[*ReaderB]{
		Injects: Inject(counterToken),
		Constructor: func(deps Injections) (*ReaderB, error) {
			c, _ := Resolve[*Counter](counterToken, deps)
			gotB = c
			return &ReaderB{Counter: c}, nil
		},
	}, false))

	c := NewContainer()
	c.AddModules(infra, modA, modB)
	mustRun(t, c)

	if gotA == nil || gotB == nil {
		t.Fatal("both cross-module consumers should have received a Counter")
	}
	if gotA != gotB {
		t.Fatal("Singleton should be shared across modules")
	}
	gotA.N = 77
	if gotB.N != 77 {
		t.Fatalf("cross-module Singleton mutation should propagate: expected 77, got %d", gotB.N)
	}
}

func TestSingletonFactorySliceSharedState(t *testing.T) {
	sliceToken := "FactorySlice"

	var gotA, gotB *[]string

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*[]string](sliceToken, Factory[*[]string]{
			ValueScope: Singleton,
			Constructor: func(deps Injections) (*[]string, error) {
				s := []string{"hello"}
				return &s, nil
			},
		}, false),
		FactoryProvider[*ReaderA]("FSliceReaderA", Factory[*ReaderA]{
			Injects: Inject(sliceToken),
			Constructor: func(deps Injections) (*ReaderA, error) {
				s, _ := Resolve[*[]string](sliceToken, deps)
				gotA = s
				return &ReaderA{}, nil
			},
		}, false),
		FactoryProvider[*ReaderB]("FSliceReaderB", Factory[*ReaderB]{
			Injects: Inject(sliceToken),
			Constructor: func(deps Injections) (*ReaderB, error) {
				s, _ := Resolve[*[]string](sliceToken, deps)
				gotB = s
				return &ReaderB{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	if gotA != gotB {
		t.Fatal("Singleton FactoryProvider should return same slice pointer")
	}
	*gotA = append(*gotA, "world")
	if len(*gotB) != 2 || (*gotB)[1] != "world" {
		t.Fatalf("Singleton slice append should be visible: got %v", *gotB)
	}
}

func TestSingletonFactoryMapSharedState(t *testing.T) {
	mapToken := "FactoryMap"

	var gotA, gotB *map[string]int

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*map[string]int](mapToken, Factory[*map[string]int]{
			ValueScope: Singleton,
			Constructor: func(deps Injections) (*map[string]int, error) {
				m := map[string]int{"init": 1}
				return &m, nil
			},
		}, false),
		FactoryProvider[*ReaderA]("FMapReaderA", Factory[*ReaderA]{
			Injects: Inject(mapToken),
			Constructor: func(deps Injections) (*ReaderA, error) {
				m, _ := Resolve[*map[string]int](mapToken, deps)
				gotA = m
				return &ReaderA{}, nil
			},
		}, false),
		FactoryProvider[*ReaderB]("FMapReaderB", Factory[*ReaderB]{
			Injects: Inject(mapToken),
			Constructor: func(deps Injections) (*ReaderB, error) {
				m, _ := Resolve[*map[string]int](mapToken, deps)
				gotB = m
				return &ReaderB{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	if gotA != gotB {
		t.Fatal("Singleton FactoryProvider should return same map pointer")
	}
	(*gotA)["added"] = 55
	if (*gotB)["added"] != 55 {
		t.Fatalf("Singleton map mutation should be visible: got %v", *gotB)
	}
}

func TestPrototypeFactorySliceIsolated(t *testing.T) {
	sliceToken := "ProtoSlice"

	var gotA, gotB *[]string

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*[]string](sliceToken, Factory[*[]string]{
			ValueScope: Prototype,
			Constructor: func(deps Injections) (*[]string, error) {
				s := []string{"base"}
				return &s, nil
			},
		}, false),
		FactoryProvider[*ReaderA]("PSliceReaderA", Factory[*ReaderA]{
			Injects: Inject(sliceToken),
			Constructor: func(deps Injections) (*ReaderA, error) {
				s, _ := Resolve[*[]string](sliceToken, deps)
				gotA = s
				return &ReaderA{}, nil
			},
		}, false),
		FactoryProvider[*ReaderB]("PSliceReaderB", Factory[*ReaderB]{
			Injects: Inject(sliceToken),
			Constructor: func(deps Injections) (*ReaderB, error) {
				s, _ := Resolve[*[]string](sliceToken, deps)
				gotB = s
				return &ReaderB{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	if gotA == gotB {
		t.Fatal("Prototype FactoryProvider should return different slice pointers")
	}
	*gotA = append(*gotA, "only-in-A")
	if len(*gotB) != 1 {
		t.Fatalf("Prototype slice mutation should be isolated: got %v", *gotB)
	}
}

func TestPrototypeFactoryMapIsolated(t *testing.T) {
	mapToken := "ProtoMap"

	var gotA, gotB *map[string]int

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*map[string]int](mapToken, Factory[*map[string]int]{
			ValueScope: Prototype,
			Constructor: func(deps Injections) (*map[string]int, error) {
				m := map[string]int{"base": 1}
				return &m, nil
			},
		}, false),
		FactoryProvider[*ReaderA]("PMapReaderA", Factory[*ReaderA]{
			Injects: Inject(mapToken),
			Constructor: func(deps Injections) (*ReaderA, error) {
				m, _ := Resolve[*map[string]int](mapToken, deps)
				gotA = m
				return &ReaderA{}, nil
			},
		}, false),
		FactoryProvider[*ReaderB]("PMapReaderB", Factory[*ReaderB]{
			Injects: Inject(mapToken),
			Constructor: func(deps Injections) (*ReaderB, error) {
				m, _ := Resolve[*map[string]int](mapToken, deps)
				gotB = m
				return &ReaderB{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	if gotA == gotB {
		t.Fatal("Prototype FactoryProvider should return different map pointers")
	}
	(*gotA)["only-in-A"] = 99
	if _, exists := (*gotB)["only-in-A"]; exists {
		t.Fatal("Prototype map mutation should be isolated")
	}
}

func TestMissingInjectionReportsNilScopeEntries(t *testing.T) {
	err := missingInjection("Cache", Injections{
		{Token: "Logger", Instance: &Logger{}},
		nil,
		{Token: "Database", Instance: &Database{}},
	})

	msg := err.Error()
	if !strings.Contains(msg, "Cache is not in the scope [Logger <nil> Database]") {
		t.Fatalf("expected nil scope entry in error, got %q", msg)
	}
	if strings.Contains(msg, "0x") {
		t.Fatalf("error should not include injection pointer addresses, got %q", msg)
	}
}

// ---------------------------------------------------------------------------
// Error propagation
// ---------------------------------------------------------------------------

func TestContainerFactoryConstructorErrorPropagatesOnRun(t *testing.T) {
	mod := NewModule("app")
	mod.Provide(FactoryProvider[*Logger]("", Factory[*Logger]{
		ValueScope: Singleton,
		Constructor: func(deps Injections) (*Logger, error) {
			return nil, errSimulated
		},
	}, false))

	c := NewContainer()
	c.AddModules(mod)
	expectError(t, c.Run(), errSimulated)
}

func TestContainerMissingDependencyReturnsError(t *testing.T) {
	mod := NewModule("app")
	mod.Provide(FactoryProvider[*UserService]("", Factory[*UserService]{
		Injects: Inject("Logger"), // Logger is never provided
		Constructor: func(deps Injections) (*UserService, error) {
			return &UserService{}, nil
		},
	}, false))

	c := NewContainer()
	c.AddModules(mod)
	expectError(t, c.Run(), ErrMissingDependency)
}

func TestContainerMissingDependencyErrorMentionsMissingToken(t *testing.T) {
	missingToken := "NonExistentService"
	mod := NewModule("app")
	mod.Provide(FactoryProvider[*UserService]("", Factory[*UserService]{
		Injects: Inject(missingToken),
		Constructor: func(deps Injections) (*UserService, error) {
			return &UserService{}, nil
		},
	}, false))

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), missingToken) {
		t.Fatalf("error should mention missing token %q, got: %v", missingToken, err)
	}
}

func TestContainerNonExportedDepNotAccessibleWhenDirectlyImported(t *testing.T) {
	logToken := CreateToken[*Logger]()

	infra := NewModule("infra")
	infra.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "private"}, false /* not exported */))

	app := NewModule("app")
	app.Import(infra)
	app.Provide(FactoryProvider[*UserService]("", Factory[*UserService]{
		Injects: Inject(logToken),
		Constructor: func(deps Injections) (*UserService, error) {
			log, err := Resolve[*Logger](logToken, deps)
			if err != nil {
				return nil, err
			}
			return &UserService{Log: log}, nil
		},
	}, false))

	c := NewContainer()
	c.AddModules(infra, app)
	expectError(t, c.Run(), ErrMissingDependency)
}

// ---------------------------------------------------------------------------
// Global modules
// ---------------------------------------------------------------------------

func TestContainerMultipleGlobalModulesBothAccessible(t *testing.T) {
	logToken := CreateToken[*Logger]()
	dbToken := CreateToken[*Database]()

	gLog := NewModule("global-log").Global()
	gLog.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "global"}, true))

	gDB := NewModule("global-db").Global()
	gDB.Provide(ValueProvider[*Database]("", &Database{DSN: "global-pg"}, true))

	var gotLog *Logger
	var gotDB *Database

	app := NewModule("app") // no explicit import — globals are visible container-wide
	app.Provide(FactoryProvider[*UserService]("", Factory[*UserService]{
		Injects: Inject(logToken, dbToken),
		Constructor: func(deps Injections) (*UserService, error) {
			log, err := Resolve[*Logger](logToken, deps)
			if err != nil {
				return nil, err
			}
			db, err := Resolve[*Database](dbToken, deps)
			if err != nil {
				return nil, err
			}
			gotLog = log
			gotDB = db
			return &UserService{Log: log, DB: db}, nil
		},
	}, false))

	c := NewContainer()
	c.AddModules(gLog, gDB, app)
	mustRun(t, c)

	if gotLog == nil || gotDB == nil {
		t.Fatal("app module should resolve providers from both global modules")
	}
	if gotLog.Prefix != "global" {
		t.Fatalf("expected prefix global, got %s", gotLog.Prefix)
	}
	if gotDB.DSN != "global-pg" {
		t.Fatalf("expected DSN global-pg, got %s", gotDB.DSN)
	}
}

func TestContainerGlobalModuleCanResolveLaterGlobalModule(t *testing.T) {
	logToken := CreateToken[*Logger]()
	dbToken := CreateToken[*Database]()

	firstGlobal := NewModule("first-global").Global()
	var gotLog *Logger
	firstGlobal.Provide(FactoryProvider[*Database](dbToken, Factory[*Database]{
		Injects: Inject(logToken),
		Constructor: func(deps Injections) (*Database, error) {
			log, err := Resolve[*Logger](logToken, deps)
			if err != nil {
				return nil, err
			}
			gotLog = log
			return &Database{DSN: "from-first"}, nil
		},
	}, true))

	secondGlobal := NewModule("second-global").Global()
	secondGlobal.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "later"}, true))

	c := NewContainer()
	c.AddModules(firstGlobal, secondGlobal)
	mustRun(t, c)

	if gotLog == nil {
		t.Fatal("earlier global module should resolve providers from later global modules")
	}
	if gotLog.Prefix != "later" {
		t.Fatalf("expected later global logger, got %s", gotLog.Prefix)
	}
}

func TestContainerGlobalModuleOwnModuleBeatsGlobal(t *testing.T) {
	logToken := CreateToken[*Logger]()

	global := NewModule("global").Global()
	global.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "global"}, true))

	var resolved *Logger

	app := NewModule("app")
	// app provides its own Logger — should shadow global
	app.Provide(
		ValueProvider[*Logger]("", &Logger{Prefix: "local"}, false),
		FactoryProvider[*UserService]("", Factory[*UserService]{
			Injects: Inject(logToken),
			Constructor: func(deps Injections) (*UserService, error) {
				log, err := Resolve[*Logger](logToken, deps)
				if err != nil {
					return nil, err
				}
				resolved = log
				return &UserService{Log: log}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(global, app)
	mustRun(t, c)

	if resolved == nil {
		t.Fatal("UserService should have been constructed")
	}
	if resolved.Prefix != "local" {
		t.Fatalf("own module provider should shadow global: expected local, got %s", resolved.Prefix)
	}
}

// TestProductionLike_LayeredApp simulates a realistic layered app:
//
//	infra (global) → Config, Logger          — available container-wide, no import needed
//	services       → DBPool, UserRepository, UserService
//	api            → UserController          (imports services)
func TestProductionLikeLayeredApp(t *testing.T) {
	configToken := "AppConfig"
	poolToken := "DBPool"
	repoToken := "UserRepository"
	userSvcToken := "UserService"
	logToken := CreateToken[*Logger]()

	// --- infrastructure (global) ---
	infraMod := NewModule("infra").Global()
	infraMod.Provide(
		ValueProvider[*AppConfig](configToken, &AppConfig{DSN: "postgres://prod", LogLevel: "info"}, true),
		ValueProvider[*Logger]("", &Logger{Prefix: "[app]"}, true),
	)

	// --- services module: DB pool + domain services ---
	// infra is global so its providers (Config, Logger) are visible here without import.
	servicesMod := NewModule("services")
	servicesMod.Provide(
		FactoryProvider[*DBPool](poolToken, Factory[*DBPool]{
			Injects:    Inject(configToken),
			ValueScope: Singleton,
			Constructor: func(deps Injections) (*DBPool, error) {
				cfg, err := Resolve[*AppConfig](configToken, deps)
				if err != nil {
					return nil, err
				}
				return &DBPool{DSN: cfg.DSN}, nil
			},
		}, true),
		FactoryProvider[*UserRepository](repoToken, Factory[*UserRepository]{
			Injects:    Inject(poolToken, configToken),
			ValueScope: Singleton,
			Constructor: func(deps Injections) (*UserRepository, error) {
				pool, err := Resolve[*DBPool](poolToken, deps)
				if err != nil {
					return nil, err
				}
				cfg, err := Resolve[*AppConfig](configToken, deps)
				if err != nil {
					return nil, err
				}
				return &UserRepository{Pool: pool, Config: cfg}, nil
			},
		}, true),
		FactoryProvider[*UserService](userSvcToken, Factory[*UserService]{
			Injects:    Inject(logToken, repoToken),
			ValueScope: Singleton,
			Constructor: func(deps Injections) (*UserService, error) {
				log, err := Resolve[*Logger](logToken, deps)
				if err != nil {
					return nil, err
				}
				repo, err := Resolve[*UserRepository](repoToken, deps)
				if err != nil {
					return nil, err
				}
				// repurpose UserService.DB to carry the resolved DSN for assertion
				return &UserService{Log: log, DB: &Database{DSN: repo.Pool.DSN}}, nil
			},
		}, true),
	)

	// --- API module ---
	var ctrl *UserController
	apiMod := NewModule("api")
	apiMod.Import(servicesMod) // Logger comes from global infra, no import needed
	apiMod.Provide(FactoryProvider[*UserController]("", Factory[*UserController]{
		Injects:    Inject(userSvcToken, logToken),
		ValueScope: Singleton,
		Constructor: func(deps Injections) (*UserController, error) {
			svc, err := Resolve[*UserService](userSvcToken, deps)
			if err != nil {
				return nil, err
			}
			log, err := Resolve[*Logger](logToken, deps)
			if err != nil {
				return nil, err
			}
			ctrl = &UserController{Service: svc, Log: log}
			return ctrl, nil
		},
	}, false))

	c := NewContainer()
	c.AddModules(infraMod, servicesMod, apiMod)
	mustRun(t, c)

	if ctrl == nil {
		t.Fatal("UserController should have been constructed")
	}
	if ctrl.Service == nil {
		t.Fatal("UserController.Service should be injected")
	}
	if ctrl.Service.DB.DSN != "postgres://prod" {
		t.Fatalf("expected DSN postgres://prod, got %s", ctrl.Service.DB.DSN)
	}
	if ctrl.Log.Prefix != "[app]" {
		t.Fatalf("expected log prefix [app], got %s", ctrl.Log.Prefix)
	}
}

func TestProductionLikeFactoryErrorBubblesUp(t *testing.T) {
	// Simulate a misconfigured connection string that causes DB init failure.
	configToken := "AppConfig"
	poolToken := "DBPool"

	infraMod := NewModule("infra").Global()
	infraMod.Provide(
		ValueProvider[*AppConfig](configToken, &AppConfig{DSN: ""}, true),
	)

	dbMod := NewModule("database") // infra is global — AppConfig visible without import
	dbMod.Provide(FactoryProvider[*DBPool](poolToken, Factory[*DBPool]{
		Injects:    Inject(configToken),
		ValueScope: Singleton,
		Constructor: func(deps Injections) (*DBPool, error) {
			cfg, _ := Resolve[*AppConfig](configToken, deps)
			if cfg.DSN == "" {
				return nil, errSimulated
			}
			return &DBPool{DSN: cfg.DSN}, nil
		},
	}, true))

	c := NewContainer()
	c.AddModules(infraMod, dbMod)
	expectError(t, c.Run(), errSimulated)
}

// ---------------------------------------------------------------------------
// Regressions
// ---------------------------------------------------------------------------

func TestContainerSharedTokenAcrossModulesIsNotACycle(t *testing.T) {
	built := map[string]int{}
	counted := func(name string) func(Injections) (*Counter, error) {
		return func(Injections) (*Counter, error) {
			built[name]++
			return &Counter{}, nil
		}
	}

	infra := NewModule("infra")
	infra.Provide(
		FactoryProvider[*Counter]("X", Factory[*Counter]{Constructor: counted("infra.X")}, false),
		FactoryProvider[*Counter]("Y", Factory[*Counter]{Injects: Inject("X"), Constructor: counted("infra.Y")}, true),
	)

	app := NewModule("app").Import(infra)
	app.Provide(FactoryProvider[*Counter]("X", Factory[*Counter]{Injects: Inject("Y"), Constructor: counted("app.X")}, false))

	c := NewContainer()
	c.AddModules(app)
	mustRun(t, c)

	for _, name := range []string{"infra.X", "infra.Y", "app.X"} {
		if built[name] != 1 {
			t.Fatalf("expected %s to be built once during Run, got %d (all: %v)", name, built[name], built)
		}
	}
}

func TestContainerMissingDependencyMessageKeepsTokensIntact(t *testing.T) {
	mod := NewModule("app")
	mod.Provide(
		ValueProvider[*Config]("DBConfig", &Config{}, false),
		FactoryProvider[*UserService]("Service", Factory[*UserService]{
			Injects:     Inject("DBConfig", "DB"),
			Constructor: func(Injections) (*UserService, error) { return &UserService{}, nil },
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	expectError(t, err, ErrMissingDependency)

	want := "gioc: missing dependency: Service requires DB, which is not visible from module app"
	if err.Error() != want {
		t.Fatalf("expected %q, got %q", want, err.Error())
	}
}

func TestContainerErrorsHaveNoTrailingSpace(t *testing.T) {
	errs := []error{
		circularDependency([]Token{"A", "B", "A"}),
		missingInjection("A", nil),
		duplicateModule("app"),
	}
	for _, err := range errs {
		if message := err.Error(); strings.TrimSpace(message) != message {
			t.Fatalf("unexpected surrounding space in %q", message)
		}
	}
}

func TestContainerConstructorCallingResolveDuringRunDoesNotDeadlock(t *testing.T) {
	c := NewContainer()
	var resolveErr error

	mod := NewModule("app")
	mod.Provide(FactoryProvider[*Logger]("", Factory[*Logger]{
		Constructor: func(Injections) (*Logger, error) {
			_, resolveErr = c.Resolve("anything")
			return &Logger{}, nil
		},
	}, false))
	c.AddModules(mod)
	mustRun(t, c)

	expectError(t, resolveErr, ErrContainerNotReady)
}

func TestContainerPrototypeConstructorCanResolveAfterRun(t *testing.T) {
	c := NewContainer()

	mod := NewModule("app")
	mod.Provide(
		ValueProvider[*Logger]("", &Logger{Prefix: "shared"}, false),
		FactoryProvider[*UserService]("", Factory[*UserService]{
			ValueScope: Prototype,
			Constructor: func(Injections) (*UserService, error) {
				log, err := Get[*Logger](c, loggerToken)
				if err != nil {
					return nil, err
				}
				return &UserService{Log: log}, nil
			},
		}, false),
	)
	c.AddModules(mod)
	mustRun(t, c)

	service, err := Get[*UserService](c, CreateToken[*UserService]())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if service.Log.Prefix != "shared" {
		t.Fatalf("expected shared logger, got %q", service.Log.Prefix)
	}
}

func TestContainerSingletonsAreScopedToTheContainer(t *testing.T) {
	mod := NewModule("app")
	mod.Provide(FactoryProvider[*Counter]("", Factory[*Counter]{
		Constructor: func(Injections) (*Counter, error) { return &Counter{}, nil },
	}, false))

	first, second := NewContainer(), NewContainer()
	for _, c := range []*Container{first, second} {
		c.AddModules(mod)
		mustRun(t, c)
	}

	a, err := Get[*Counter](first, CreateToken[*Counter]())
	if err != nil {
		t.Fatalf("first container: %v", err)
	}
	b, err := Get[*Counter](second, CreateToken[*Counter]())
	if err != nil {
		t.Fatalf("second container: %v", err)
	}
	if a == b {
		t.Fatal("each container should build its own singleton")
	}
}

func TestContainerProviderReturningNilInjectionFailsRun(t *testing.T) {
	mod := NewModule("app").Provide(nilInjectionProvider{})

	c := NewContainer()
	c.AddModules(mod)
	expectError(t, c.Run(), ErrNilInjection)
}

func TestContainerGlobalModuleHidesNonExportedProviders(t *testing.T) {
	global := NewModule("global").Global()
	global.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "private"}, false))

	app := NewModule("app")
	app.Provide(FactoryProvider[*UserService]("", Factory[*UserService]{
		Injects:     Inject(loggerToken),
		Constructor: func(Injections) (*UserService, error) { return &UserService{}, nil },
	}, false))

	c := NewContainer()
	c.AddModules(global, app)
	expectError(t, c.Run(), ErrMissingDependency)
}

func TestContainerGlobalModuleDoesNotPassOnItsImports(t *testing.T) {
	hidden := NewModule("hidden").Provide(ValueProvider[*Cache]("", &Cache{}, true))
	global := NewModule("global").Global().Import(hidden)

	app := NewModule("app")
	app.Provide(FactoryProvider[*UserService]("", Factory[*UserService]{
		Injects:     Inject(CreateToken[*Cache]()),
		Constructor: func(Injections) (*UserService, error) { return &UserService{}, nil },
	}, false))

	c := NewContainer()
	c.AddModules(global, app)
	expectError(t, c.Run(), ErrMissingDependency)
}

func TestContainerModuleCycleExposesCycleTokens(t *testing.T) {
	a := NewModule("A")
	b := NewModule("B")
	a.Import(b)
	b.Import(a)

	c := NewContainer()
	c.AddModules(a)
	err := c.Run()

	cycleErr, ok := errors.AsType[*CircularInjectionError](err)
	if !ok {
		t.Fatalf("expected CircularInjectionError, got %T", err)
	}
	expectError(t, err, ErrCircularModule)
	if want := []Token{"A", "B", "A"}; !slices.Equal(cycleErr.Tokens, want) {
		t.Fatalf("expected cycle %v, got %v", want, cycleErr.Tokens)
	}
}

func TestContainerResolveUnknownModuleNamesIt(t *testing.T) {
	c := NewContainer()
	mustRun(t, c)

	_, err := c.Resolve(loggerToken, NewModule("other"))
	expectError(t, err, ErrUnknownModule)
	if want := "gioc: module is not registered in the container: other"; err.Error() != want {
		t.Fatalf("expected %q, got %q", want, err.Error())
	}
}

func TestContainerAddModulesDuringRunIsRejected(t *testing.T) {
	c := NewContainer()
	var addErr error

	mod := NewModule("app").Provide(FactoryProvider[*Logger]("", Factory[*Logger]{
		Constructor: func(Injections) (*Logger, error) {
			addErr = c.AddModules(NewModule("late"))
			return &Logger{}, nil
		},
	}, false))
	c.AddModules(mod)
	mustRun(t, c)

	expectError(t, addErr, ErrRegistrationClosed)
}
