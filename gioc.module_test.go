package gioc

import "testing"

func TestModule_ProvideAndLookup(t *testing.T) {
	mod := NewModule("app")
	p := ValueProvider[*Logger]("", &Logger{Prefix: "app"}, false)
	mod.Provide(p)

	found := mod.lookup(p.Token())
	if found == nil {
		t.Fatal("should find provider in own module")
	}
}

func TestModule_LookupMissing(t *testing.T) {
	mod := NewModule("app")
	found := mod.lookup("NonExistent")
	if found != nil {
		t.Fatal("should return nil for unknown token")
	}
}

func TestModule_ImportLookup(t *testing.T) {
	infra := NewModule("infra")
	p := ValueProvider[*Database]("", &Database{DSN: "pg"}, true)
	infra.Provide(p)

	app := NewModule("app")
	app.Import(infra)

	found := app.lookup(p.Token())
	if found == nil {
		t.Fatal("should find provider from imported module")
	}
}

func TestModule_ImportChainDoesNotTransit(t *testing.T) {
	c := NewModule("C")
	c.Provide(ValueProvider[*Cache]("", &Cache{Addr: "redis"}, true))

	b := NewModule("B")
	b.Import(c)

	a := NewModule("A")
	a.Import(b)

	found := a.lookup(CreateToken[Cache]())
	if found != nil {
		t.Fatal("transitive import should NOT expose providers (only direct imports)")
	}
}

func TestModule_MultipleImports(t *testing.T) {
	m1 := NewModule("m1")
	m1.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "m1"}, false))

	m2 := NewModule("m2")
	m2.Provide(ValueProvider[*Database]("", &Database{DSN: "pg"}, false))

	app := NewModule("app")
	app.Import(m1, m2)

	if app.lookup(CreateToken[Logger]()) != nil {
		t.Fatal("should not find Logger from m1")
	}
	if app.lookup(CreateToken[Database]()) != nil {
		t.Fatal("should not find Database from m2")
	}
}

func TestModule_OwnProviderShadowsImport(t *testing.T) {
	infra := NewModule("infra")
	infra.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "infra"}, false))

	app := NewModule("app")
	app.Import(infra)
	app.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "app-local"}, false))

	found := app.lookup(CreateToken[Logger]())
	if found == nil {
		t.Fatal("should find provider")
	}

	inj, _ := found.Create(nil)
	log := inj.Instance.(*Logger)
	if log.Prefix != "app-local" {
		t.Fatalf("own provider should shadow import, got prefix %s", log.Prefix)
	}
}

func TestModule_ProvidersCount(t *testing.T) {
	mod := NewModule("m")
	mod.Provide(
		ValueProvider[*Logger]("", &Logger{}, false),
		ValueProvider[*Database]("", &Database{}, false),
		ValueProvider[*Cache]("", &Cache{}, false),
	)
	if len(mod.providerList()) != 3 {
		t.Fatalf("expected 3 providers, got %d", len(mod.providerList()))
	}
}

func TestModule_ProvideExportAddsToExports(t *testing.T) {
	mod := NewModule("m")
	mod.Provide(ValueProvider[*Logger]("", &Logger{}, true))
	mod.Provide(ValueProvider[*Database]("", &Database{}, false))

	_, logExported := mod.exports[CreateToken[Logger]()]
	_, dbExported := mod.exports[CreateToken[Database]()]

	if !logExported {
		t.Fatal("Logger should be in exports map")
	}
	if dbExported {
		t.Fatal("Database should NOT be in exports map")
	}
}

func TestModule_DuplicateTokenOverwrites(t *testing.T) {
	mod := NewModule("m")
	mod.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "first"}, false))
	mod.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "second"}, false))

	found := mod.lookup(CreateToken[Logger]())
	inj, _ := found.Create(nil)
	log := inj.Instance.(*Logger)
	if log.Prefix != "second" {
		t.Fatalf("last provider should win, got prefix %s", log.Prefix)
	}
}

func TestModule_DuplicateTokenClearsExportWhenReplacementIsPrivate(t *testing.T) {
	infra := NewModule("infra")
	infra.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "public"}, true))
	infra.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "private"}, false))

	app := NewModule("app")
	app.Import(infra)

	if found := app.lookup(CreateToken[Logger]()); found != nil {
		t.Fatal("replacement provider should not inherit the previous export flag")
	}
}

func TestModule_ProvideNilReturnsRunError(t *testing.T) {
	mod := NewModule("app")
	mod.Provide(nil)

	c := NewContainer()
	if err := c.AddModules(mod); err != nil {
		t.Fatalf("unexpected AddModules error: %v", err)
	}

	if err := c.Run(); err == nil {
		t.Fatal("expected nil provider registration error")
	}
}

func TestModule_SameProviderCannotBeAssignedToMultipleModules(t *testing.T) {
	provider := ValueProvider[*Logger]("", &Logger{Prefix: "shared"}, true)

	first := NewModule("first")
	first.Provide(provider)

	second := NewModule("second")
	second.Provide(provider)

	c := NewContainer()
	if err := c.AddModules(first, second); err != nil {
		t.Fatalf("unexpected AddModules error: %v", err)
	}

	if err := c.Run(); err == nil {
		t.Fatal("expected provider assignment error")
	}
	if provider.AssignedTo() != first {
		t.Fatal("provider should remain assigned to the original module")
	}
}

func TestModuleSelfImport(t *testing.T) {
	a := NewModule("A")
	a.Import(a)

	c := NewContainer()
	c.AddModules(a)
	err := c.Run()
	if err == nil {
		t.Fatal("expected error for self-importing module")
	}
}

// ---------------------------------------------------------------------------
// Export flag: enforced by module.lookup.
// Only providers marked as exportable are visible to importing modules.
// Non-exported providers are hidden even from direct importers.
// ---------------------------------------------------------------------------

func TestModule_NonExportedProviderNotVisibleViaDirectImport(t *testing.T) {
	infra := NewModule("infra")
	// Logger is provided but NOT exported (false)
	infra.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "private"}, false))

	app := NewModule("app")
	app.Import(infra)

	// module.lookup enforces exports — non-exported provider is NOT accessible
	found := app.lookup(CreateToken[Logger]())
	if found != nil {
		t.Fatal("non-exported provider should not be visible to importing module")
	}
}
