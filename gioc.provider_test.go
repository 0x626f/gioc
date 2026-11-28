package gioc

import "testing"

func TestValueProviderCreateReturnsInjection(t *testing.T) {
	db := &Database{DSN: "postgres://localhost"}
	p := ValueProvider[*Database]("", db, false)

	inj, err := p.Create(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if inj.Instance != db {
		t.Fatal("instance should be the same pointer")
	}
	if inj.Token != databaseToken {
		t.Fatalf("expected token %s, got %s", databaseToken, inj.Token)
	}
}

func TestValueProviderAutoToken(t *testing.T) {
	p := ValueProvider[*Logger]("", &Logger{}, false)
	if p.Token() != loggerToken {
		t.Fatalf("auto token should be %s, got %s", loggerToken, p.Token())
	}
}

func TestValueProviderCustomToken(t *testing.T) {
	p := ValueProvider[*Logger]("my-logger", &Logger{}, false)
	if p.Token() != "my-logger" {
		t.Fatalf("expected my-logger, got %s", p.Token())
	}
}

func TestValueProviderAlwaysSingleton(t *testing.T) {
	p := ValueProvider[*Logger]("", &Logger{}, false)
	if p.Scope() != Singleton {
		t.Fatal("ValueProvider scope should always be Singleton")
	}
}

func TestValueProviderNoInjections(t *testing.T) {
	p := ValueProvider[*Logger]("", &Logger{}, false)
	if len(p.Injections()) != 0 {
		t.Fatal("ValueProvider should have no injections")
	}
}

func TestValueProviderCreateIdempotent(t *testing.T) {
	db := &Database{DSN: "pg"}
	p := ValueProvider[*Database]("", db, false)

	a, _ := p.Create(nil)
	b, _ := p.Create(nil)
	if a.Instance != b.Instance {
		t.Fatal("ValueProvider should return the same object every time")
	}
}

func TestValueProviderExportFlag(t *testing.T) {
	p1 := ValueProvider[*Logger]("", &Logger{}, true)
	p2 := ValueProvider[*Logger]("", &Logger{}, false)
	if !p1.Exportable() {
		t.Fatal("expected exportable=true")
	}
	if p2.Exportable() {
		t.Fatal("expected exportable=false")
	}
}

func TestFactoryProviderPrototype(t *testing.T) {
	calls := 0
	p := FactoryProvider[*Logger]("", Factory[*Logger]{
		ValueScope: Prototype,
		Constructor: func(deps Injections) (*Logger, error) {
			calls++
			return &Logger{Prefix: "v"}, nil
		},
	}, false)

	a, err := p.Create(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b, err := p.Create(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 2 {
		t.Fatalf("factory should be called twice for Prototype, got %d", calls)
	}
	if a == b {
		t.Fatal("Prototype should return different Injection pointers")
	}
}

func TestFactoryProviderLeavesSingletonCachingToTheContainer(t *testing.T) {
	calls := 0
	p := FactoryProvider[*Logger]("", Factory[*Logger]{
		ValueScope: Singleton,
		Constructor: func(deps Injections) (*Logger, error) {
			calls++
			return &Logger{Prefix: "v"}, nil
		},
	}, false)

	if _, err := p.Create(nil); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	if _, err := p.Create(nil); err != nil {
		t.Fatalf("second Create: %v", err)
	}
	if calls != 2 {
		t.Fatalf("Create should call the constructor every time, got %d calls", calls)
	}
}

func TestFactoryProviderCopiesInjects(t *testing.T) {
	injects := Inject("Logger")
	p := FactoryProvider[*UserService]("", Factory[*UserService]{Injects: injects}, false)

	injects[0] = "Changed"
	if got := p.Injections(); got[0] != "Logger" {
		t.Fatalf("expected injects to be copied, got %v", got)
	}
}

func TestFactoryProviderAutoToken(t *testing.T) {
	p := FactoryProvider[*Logger]("", Factory[*Logger]{
		Constructor: func(deps Injections) (*Logger, error) {
			return &Logger{}, nil
		},
	}, false)
	if p.Token() != loggerToken {
		t.Fatalf("auto token should be %s, got %s", loggerToken, p.Token())
	}
}

func TestFactoryProviderCustomToken(t *testing.T) {
	p := FactoryProvider[*Logger]("custom-logger", Factory[*Logger]{
		Constructor: func(deps Injections) (*Logger, error) {
			return &Logger{}, nil
		},
	}, false)
	if p.Token() != "custom-logger" {
		t.Fatalf("expected custom-logger, got %s", p.Token())
	}
}

func TestFactoryProviderSingletonCreateUsesDerivedToken(t *testing.T) {
	p := FactoryProvider[*Logger]("", Factory[*Logger]{
		Constructor: func(deps Injections) (*Logger, error) {
			return &Logger{}, nil
		},
	}, false)

	inj, err := p.Create(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if inj.Token != loggerToken {
		t.Fatalf("expected token %s, got %q", loggerToken, inj.Token)
	}
}

func TestFactoryProviderPrototypeCreateUsesDerivedToken(t *testing.T) {
	p := FactoryProvider[*Logger]("", Factory[*Logger]{
		ValueScope: Prototype,
		Constructor: func(deps Injections) (*Logger, error) {
			return &Logger{}, nil
		},
	}, false)

	inj, err := p.Create(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if inj.Token != loggerToken {
		t.Fatalf("expected token %s, got %q", loggerToken, inj.Token)
	}
}

func TestFactoryProviderInjectionsReturnsInjects(t *testing.T) {
	p := FactoryProvider[*UserService]("", Factory[*UserService]{
		Injects: Inject("Logger", "Database"),
		Constructor: func(deps Injections) (*UserService, error) {
			return &UserService{}, nil
		},
	}, false)

	got := p.Injections()
	if len(got) != 2 {
		t.Fatalf("Injections() should return 2 tokens, got %d: %v", len(got), got)
	}
}

func TestFactoryProviderReceivesInjections(t *testing.T) {
	logToken := CreateToken[*Logger]()
	dbToken := CreateToken[*Database]()

	p := FactoryProvider[*UserService]("", Factory[*UserService]{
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
			return &UserService{Log: log, DB: db}, nil
		},
	}, false)

	injections := []*Injection{
		{Token: logToken, Instance: &Logger{Prefix: "test"}},
		{Token: dbToken, Instance: &Database{DSN: "pg"}},
	}

	inj, err := p.Create(injections)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	svc, ok := inj.Instance.(*UserService)
	if !ok {
		t.Fatal("instance should be *UserService")
	}
	if svc.Log.Prefix != "test" {
		t.Fatalf("expected prefix test, got %s", svc.Log.Prefix)
	}
	if svc.DB.DSN != "pg" {
		t.Fatalf("expected DSN pg, got %s", svc.DB.DSN)
	}
}

func TestNewFactory(t *testing.T) {
	constructor := func(deps Injections) (*Logger, error) {
		return &Logger{Prefix: "new"}, nil
	}

	factory := NewFactory[*Logger](Inject("Logger"), Prototype, constructor)

	if len(factory.Injects) != 1 || factory.Injects[0] != "Logger" {
		t.Fatalf("unexpected injects: %v", factory.Injects)
	}
	if factory.ValueScope != Prototype {
		t.Fatalf("expected Prototype scope, got %v", factory.ValueScope)
	}
	log, err := factory.Constructor(nil)
	if err != nil {
		t.Fatalf("unexpected constructor error: %v", err)
	}
	if log.Prefix != "new" {
		t.Fatalf("expected prefix new, got %s", log.Prefix)
	}
}

func TestFactoryProviderExportFlag(t *testing.T) {
	p := FactoryProvider[*Logger]("", Factory[*Logger]{
		Constructor: func(deps Injections) (*Logger, error) { return &Logger{}, nil },
	}, true)
	if !p.Exportable() {
		t.Fatal("expected exportable")
	}
}

func TestFactoryProviderScopeField(t *testing.T) {
	p1 := FactoryProvider[*Logger]("", Factory[*Logger]{ValueScope: Singleton}, false)
	p2 := FactoryProvider[*Logger]("", Factory[*Logger]{ValueScope: Prototype}, false)
	if p1.Scope() != Singleton {
		t.Fatal("expected Singleton")
	}
	if p2.Scope() != Prototype {
		t.Fatal("expected Prototype")
	}
}

func TestFactoryProviderRequiresConstructor(t *testing.T) {
	p := FactoryProvider[*Logger]("", Factory[*Logger]{ValueScope: Prototype}, false)

	_, err := p.Create(nil)
	expectError(t, err, ErrMissingConstructor)

	c := NewContainer()
	c.AddModules(NewModule("app").Provide(p))
	expectError(t, c.Run(), ErrMissingConstructor)
}

func TestValueProviderInjectSlice(t *testing.T) {
	items := []string{"alpha", "beta", "gamma"}
	sliceToken := "StringSlice"

	var received []string

	mod := NewModule("app")
	mod.Provide(
		ValueProvider[[]string](sliceToken, items, false),
		FactoryProvider[*SliceConsumer]("", Factory[*SliceConsumer]{
			Injects: Inject(sliceToken),
			Constructor: func(deps Injections) (*SliceConsumer, error) {
				s, err := Resolve[[]string](sliceToken, deps)
				if err != nil {
					return nil, err
				}
				received = s
				return &SliceConsumer{Items: s}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	if len(received) != 3 {
		t.Fatalf("expected 3 items, got %d", len(received))
	}
	if received[0] != "alpha" || received[1] != "beta" || received[2] != "gamma" {
		t.Fatalf("unexpected slice contents: %v", received)
	}
}

func TestValueProviderInjectMap(t *testing.T) {
	table := map[string]int{"x": 1, "y": 2, "z": 3}
	mapToken := "IntMap"

	var received map[string]int

	mod := NewModule("app")
	mod.Provide(
		ValueProvider[map[string]int](mapToken, table, false),
		FactoryProvider[*MapConsumer]("", Factory[*MapConsumer]{
			Injects: Inject(mapToken),
			Constructor: func(deps Injections) (*MapConsumer, error) {
				m, err := Resolve[map[string]int](mapToken, deps)
				if err != nil {
					return nil, err
				}
				received = m
				return &MapConsumer{Table: m}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	if len(received) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(received))
	}
	if received["x"] != 1 || received["y"] != 2 || received["z"] != 3 {
		t.Fatalf("unexpected map contents: %v", received)
	}
}

func TestFactoryProviderInjectSlice(t *testing.T) {
	sliceToken := "StringSlice"

	var received []string

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*[]string](sliceToken, Factory[*[]string]{
			ValueScope: Singleton,
			Constructor: func(deps Injections) (*[]string, error) {
				s := []string{"one", "two", "three"}
				return &s, nil
			},
		}, false),
		FactoryProvider[*SliceConsumer]("", Factory[*SliceConsumer]{
			Injects: Inject(sliceToken),
			Constructor: func(deps Injections) (*SliceConsumer, error) {
				s, err := Resolve[*[]string](sliceToken, deps)
				if err != nil {
					return nil, err
				}
				received = *s
				return &SliceConsumer{Items: *s}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	if len(received) != 3 {
		t.Fatalf("expected 3 items, got %d", len(received))
	}
	if received[0] != "one" || received[2] != "three" {
		t.Fatalf("unexpected slice contents: %v", received)
	}
}

func TestFactoryProviderInjectMap(t *testing.T) {
	mapToken := "IntMap"

	var received map[string]int

	mod := NewModule("app")
	mod.Provide(
		FactoryProvider[*map[string]int](mapToken, Factory[*map[string]int]{
			ValueScope: Singleton,
			Constructor: func(deps Injections) (*map[string]int, error) {
				m := map[string]int{"a": 10, "b": 20}
				return &m, nil
			},
		}, false),
		FactoryProvider[*MapConsumer]("", Factory[*MapConsumer]{
			Injects: Inject(mapToken),
			Constructor: func(deps Injections) (*MapConsumer, error) {
				m, err := Resolve[*map[string]int](mapToken, deps)
				if err != nil {
					return nil, err
				}
				received = *m
				return &MapConsumer{Table: *m}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	if len(received) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(received))
	}
	if received["a"] != 10 || received["b"] != 20 {
		t.Fatalf("unexpected map contents: %v", received)
	}
}

func TestValueProviderSharedSliceStateBetweenConsumers(t *testing.T) {
	items := []string{"initial"}
	sliceToken := "SharedSlice"

	var gotA, gotB []string

	mod := NewModule("app")
	mod.Provide(
		ValueProvider[[]string](sliceToken, items, false),
		FactoryProvider[*ReaderA]("SliceReaderA", Factory[*ReaderA]{
			Injects: Inject(sliceToken),
			Constructor: func(deps Injections) (*ReaderA, error) {
				s, _ := Resolve[[]string](sliceToken, deps)
				gotA = s
				return &ReaderA{}, nil
			},
		}, false),
		FactoryProvider[*ReaderB]("SliceReaderB", Factory[*ReaderB]{
			Injects: Inject(sliceToken),
			Constructor: func(deps Injections) (*ReaderB, error) {
				s, _ := Resolve[[]string](sliceToken, deps)
				gotB = s
				return &ReaderB{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	gotA[0] = "mutated"
	if gotB[0] != "mutated" {
		t.Fatalf("slice state should be shared via ValueProvider: expected 'mutated', got %q", gotB[0])
	}
}

func TestValueProviderSharedMapStateBetweenConsumers(t *testing.T) {
	table := map[string]int{"key": 1}
	mapToken := "SharedMap"

	var gotA, gotB map[string]int

	mod := NewModule("app")
	mod.Provide(
		ValueProvider[map[string]int](mapToken, table, false),
		FactoryProvider[*ReaderA]("MapReaderA", Factory[*ReaderA]{
			Injects: Inject(mapToken),
			Constructor: func(deps Injections) (*ReaderA, error) {
				m, _ := Resolve[map[string]int](mapToken, deps)
				gotA = m
				return &ReaderA{}, nil
			},
		}, false),
		FactoryProvider[*ReaderB]("MapReaderB", Factory[*ReaderB]{
			Injects: Inject(mapToken),
			Constructor: func(deps Injections) (*ReaderB, error) {
				m, _ := Resolve[map[string]int](mapToken, deps)
				gotB = m
				return &ReaderB{}, nil
			},
		}, false),
	)

	c := NewContainer()
	c.AddModules(mod)
	mustRun(t, c)

	gotA["key"] = 999
	gotA["new"] = 42
	if gotB["key"] != 999 {
		t.Fatalf("map mutation should be visible: expected 999, got %d", gotB["key"])
	}
	if gotB["new"] != 42 {
		t.Fatalf("map insertion should be visible: expected 42, got %d", gotB["new"])
	}
}
