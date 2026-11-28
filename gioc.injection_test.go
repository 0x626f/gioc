package gioc

import (
	"errors"
	"strings"
	"testing"
)

func TestResolveFindsLaterEntry(t *testing.T) {
	injections := []*Injection{
		{Token: "A", Instance: &Logger{Prefix: "a"}},
		{Token: "B", Instance: &Logger{Prefix: "b"}},
	}
	log, err := Resolve[*Logger]("B", injections)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if log.Prefix != "b" {
		t.Fatalf("expected prefix b, got %s", log.Prefix)
	}
}

func TestResolveReportsMissingToken(t *testing.T) {
	_, err := Resolve[*Database]("Missing", nil)
	expectError(t, err, ErrMissingInjection)
}

func TestResolveReportsMissingTokenInEmptyInjections(t *testing.T) {
	_, err := Resolve[*Database]("X", []*Injection{})
	expectError(t, err, ErrMissingInjection)
}

func TestResolveSkipsNilEntries(t *testing.T) {
	injections := Injections{nil, {Token: "Database", Instance: &Database{DSN: "pg"}}}

	db, err := Resolve[*Database]("Database", injections)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if db.DSN != "pg" {
		t.Fatalf("expected DSN pg, got %s", db.DSN)
	}

	_, err = Resolve[*Database]("Missing", Injections{nil})
	expectError(t, err, ErrMissingInjection)
}

// ---------------------------------------------------------------------------
// Resolve helper
// ---------------------------------------------------------------------------

func TestResolveHappyPath(t *testing.T) {
	inj := &Injection{Token: "Logger", Instance: &Logger{Prefix: "ok"}}
	log, err := Resolve[*Logger]("Logger", Injections{inj})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if log.Prefix != "ok" {
		t.Fatalf("expected prefix ok, got %s", log.Prefix)
	}
}

func TestResolveWrongType(t *testing.T) {
	inj := &Injection{Token: "Logger", Instance: "not-a-logger"}
	_, err := Resolve[*Logger]("Logger", Injections{inj})
	if err == nil {
		t.Fatal("expected error for wrong type")
	}
}

func TestResolveNilInstanceWrongTypeReturnsError(t *testing.T) {
	inj := &Injection{Token: "Logger", Instance: nil}
	_, err := Resolve[*Logger]("Logger", Injections{inj})
	if err == nil {
		t.Fatal("expected error for nil instance")
	}
}

func TestResolveStandardLibraryPointer(t *testing.T) {
	var w strings.Builder
	w.WriteString("hello")
	inj := &Injection{Token: "Builder", Instance: &w}
	got, err := Resolve[*strings.Builder]("Builder", Injections{inj})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.String() != "hello" {
		t.Fatalf("expected hello, got %s", got.String())
	}
}

func TestInjectionsResolve(t *testing.T) {
	want := &Logger{}
	injections := Injections{{Token: "Logger", Instance: want}}

	got, err := injections.Resolve("Logger")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Fatal("expected Resolve to return the matching instance")
	}
}

func TestInjectionsResolveMissingTokenReportsScopeTokens(t *testing.T) {
	injections := Injections{
		{Token: "Logger", Instance: &Logger{}},
		{Token: "Database", Instance: &Database{}},
	}

	_, err := injections.Resolve("Cache")
	if err == nil {
		t.Fatal("expected missing injection error")
	}

	expectError(t, err, ErrMissingInjection)
	msg := err.Error()
	if !strings.Contains(msg, "Cache is not in the scope [Logger Database]") {
		t.Fatalf("expected scope tokens in error, got %q", msg)
	}
	if strings.Contains(msg, "0x") {
		t.Fatalf("error should not include injection pointer addresses, got %q", msg)
	}
}

func TestMustResolveHappyPath(t *testing.T) {
	injections := Injections{
		{Token: "Logger", Instance: &Logger{Prefix: "ok"}},
	}

	log := MustResolve[*Logger]("Logger", injections)
	if log.Prefix != "ok" {
		t.Fatalf("expected prefix ok, got %s", log.Prefix)
	}
}

func TestMustResolvePanicsOnError(t *testing.T) {
	expectPanic(t, ErrMissingInjection, func() { MustResolve[*Logger]("Logger", nil) })
}

func TestInjectionsMustResolve(t *testing.T) {
	want := &Logger{}
	injections := Injections{{Token: "Logger", Instance: want}}

	got := injections.MustResolve("Logger")
	if got != want {
		t.Fatal("expected MustResolve to return the matching instance")
	}
}

func TestInjectionsMustResolvePanicsOnError(t *testing.T) {
	expectPanic(t, ErrMissingInjection, func() { Injections(nil).MustResolve("Logger") })
}

// ---------------------------------------------------------------------------
// Require helper
// ---------------------------------------------------------------------------

func TestRequireAllPresent(t *testing.T) {
	injections := Injections{
		{Token: "Logger", Instance: &Logger{}},
		{Token: "Database", Instance: &Database{}},
	}
	// should not panic
	injections.Require("Logger", "Database")
}

func TestRequireMissingTokenPanics(t *testing.T) {
	injections := Injections{
		{Token: "Logger", Instance: &Logger{}},
	}
	expectPanic(t, ErrMissingInjection, func() { injections.Require("Logger", "Database") })
}

func TestRequireMissingTokenReportsScopeTokens(t *testing.T) {
	injections := Injections{
		{Token: "Logger", Instance: &Logger{}},
		{Token: "Database", Instance: &Database{}},
	}

	defer func() {
		r := recover()
		err, ok := r.(error)
		if !ok || !errors.Is(err, ErrMissingInjection) {
			t.Fatalf("expected ErrMissingInjection panic, got %v", r)
		}

		msg := err.Error()
		if !strings.Contains(msg, "Cache is not in the scope [Logger Database]") {
			t.Fatalf("expected scope tokens in error, got %q", msg)
		}
		if strings.Contains(msg, "0x") {
			t.Fatalf("error should not include injection pointer addresses, got %q", msg)
		}
	}()

	injections.Require("Logger", "Cache")
}

func TestRequireEmptyInjectionsPanics(t *testing.T) {
	expectPanic(t, ErrMissingInjection, func() { Injections(nil).Require("Logger") })
}

func TestRequireSkipsNilEntries(t *testing.T) {
	expectPanic(t, ErrMissingInjection, func() { Injections{nil}.Require("Logger") })
}

func TestRequireNoTokensNoOp(t *testing.T) {
	// zero required tokens — must not panic even with empty injections
	Injections(nil).Require()
}

func TestInjectionsRequire(t *testing.T) {
	injections := Injections{
		{Token: "Logger", Instance: &Logger{}},
	}

	// should not panic
	injections.Require("Logger")
}
