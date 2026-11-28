package gioc

import (
	"slices"
	"testing"
)

func TestModuleProvideAndLookup(t *testing.T) {
	mod := NewModule("app")
	p := ValueProvider[*Logger]("", &Logger{Prefix: "app"}, false)
	mod.Provide(p)

	found := mod.lookup(p.Token())
	if found == nil {
		t.Fatal("should find provider in own module")
	}
}

func TestModuleLookupMissing(t *testing.T) {
	mod := NewModule("app")
	found := mod.lookup("NonExistent")
	if found != nil {
		t.Fatal("should return nil for unknown token")
	}
}

func TestModuleImportLookup(t *testing.T) {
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

func TestModuleImportChainDoesNotTransit(t *testing.T) {
	c := NewModule("C")
	c.Provide(ValueProvider[*Cache]("", &Cache{Addr: "redis"}, true))

	b := NewModule("B")
	b.Import(c)

	a := NewModule("A")
	a.Import(b)

	found := a.lookup(CreateToken[*Cache]())
	if found != nil {
		t.Fatal("transitive import should NOT expose providers (only direct imports)")
	}
}

func TestModuleHidesNonExportedProvidersOfEveryImport(t *testing.T) {
	m1 := NewModule("m1")
	m1.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "m1"}, false))

	m2 := NewModule("m2")
	m2.Provide(ValueProvider[*Database]("", &Database{DSN: "pg"}, false))

	app := NewModule("app")
	app.Import(m1, m2)

	if app.lookup(CreateToken[*Logger]()) != nil {
		t.Fatal("should not find Logger from m1")
	}
	if app.lookup(CreateToken[*Database]()) != nil {
		t.Fatal("should not find Database from m2")
	}
}

func TestModuleOwnProviderShadowsImport(t *testing.T) {
	infra := NewModule("infra")
	infra.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "infra"}, false))

	app := NewModule("app")
	app.Import(infra)
	app.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "app-local"}, false))

	found := app.lookup(CreateToken[*Logger]())
	if found == nil {
		t.Fatal("should find provider")
	}

	inj, _ := found.Create(nil)
	log := inj.Instance.(*Logger)
	if log.Prefix != "app-local" {
		t.Fatalf("own provider should shadow import, got prefix %s", log.Prefix)
	}
}

func TestModuleProvidersKeepRegistrationOrder(t *testing.T) {
	mod := NewModule("m")
	mod.Provide(
		ValueProvider[*Logger]("", &Logger{}, false),
		ValueProvider[*Database]("", &Database{}, false),
		ValueProvider[*Cache]("", &Cache{}, false),
	)

	var got []Token
	for _, provider := range mod.providers {
		got = append(got, provider.Token())
	}
	want := []Token{CreateToken[*Logger](), CreateToken[*Database](), CreateToken[*Cache]()}
	if !slices.Equal(got, want) {
		t.Fatalf("expected providers %v, got %v", want, got)
	}
}

func TestModuleDuplicateTokenIsRejected(t *testing.T) {
	first := ValueProvider[*Logger]("", &Logger{Prefix: "first"}, false)
	mod := NewModule("m")
	mod.Provide(first)
	mod.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "second"}, false))

	if found := mod.lookup(CreateToken[*Logger]()); found != first {
		t.Fatal("the first provider should stay registered")
	}

	c := NewContainer()
	c.AddModules(mod)
	expectError(t, c.Run(), ErrDuplicateProvider)
}

func TestModuleCollectsEveryRegistrationError(t *testing.T) {
	mod := NewModule("app").
		Import(nil).
		Provide(nil, ValueProvider[*Logger]("", &Logger{}, false), ValueProvider[*Logger]("", &Logger{}, false))

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	for _, target := range []error{ErrNilModule, ErrNilProvider, ErrDuplicateProvider} {
		expectError(t, err, target)
	}
}

func TestModuleProvideNilReturnsRunError(t *testing.T) {
	mod := NewModule("app")
	mod.Provide(nil)

	c := NewContainer()
	if err := c.AddModules(mod); err != nil {
		t.Fatalf("unexpected AddModules error: %v", err)
	}

	expectError(t, c.Run(), ErrNilProvider)
}

func TestModuleSameProviderCannotBeAssignedToMultipleModules(t *testing.T) {
	provider := ValueProvider[*Logger]("", &Logger{Prefix: "shared"}, true)

	first := NewModule("first")
	first.Provide(provider)

	second := NewModule("second")
	second.Provide(provider)

	c := NewContainer()
	if err := c.AddModules(first, second); err != nil {
		t.Fatalf("unexpected AddModules error: %v", err)
	}

	expectError(t, c.Run(), ErrProviderAlreadyAssigned)
}

func TestModuleSelfImportIsACycle(t *testing.T) {
	a := NewModule("A")
	a.Import(a)

	c := NewContainer()
	c.AddModules(a)
	expectError(t, c.Run(), ErrCircularModule)
}

// ---------------------------------------------------------------------------
// Export flag: enforced by module.lookup.
// Only providers marked as exportable are visible to importing modules.
// Non-exported providers are hidden even from direct importers.
// ---------------------------------------------------------------------------

func TestModuleNonExportedProviderNotVisibleViaDirectImport(t *testing.T) {
	infra := NewModule("infra")
	// Logger is provided but NOT exported (false)
	infra.Provide(ValueProvider[*Logger]("", &Logger{Prefix: "private"}, false))

	app := NewModule("app")
	app.Import(infra)

	// module.lookup enforces exports — non-exported provider is NOT accessible
	found := app.lookup(CreateToken[*Logger]())
	if found != nil {
		t.Fatal("non-exported provider should not be visible to importing module")
	}
}

func TestModuleRejectsTypedNilProvider(t *testing.T) {
	var provider *ValueProviderInjection[*Logger]
	mod := NewModule("app").Provide(provider)

	c := NewContainer()
	c.AddModules(mod)
	expectError(t, c.Run(), ErrNilProvider)
}

func TestModuleZeroValueAcceptsProviders(t *testing.T) {
	var mod Module
	provider := ValueProvider[*Logger]("", &Logger{}, false)
	mod.Provide(provider)

	if found := mod.lookup(loggerToken); found != provider {
		t.Fatal("zero Module should register providers")
	}
}

func TestModuleRegistrationErrorNamesTheModule(t *testing.T) {
	mod := NewModule("app").Provide(nil)

	c := NewContainer()
	c.AddModules(mod)
	err := c.Run()
	if want := "gioc: provider is nil in module app"; err == nil || err.Error() != want {
		t.Fatalf("expected %q, got %v", want, err)
	}
}
