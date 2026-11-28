package gioc

import (
	"strings"
	"testing"
)

func TestDerive_HappyPath(t *testing.T) {
	injections := []*Injection{
		{Token: "Database", Instance: &Database{DSN: "pg"}},
		{Token: "Logger", Instance: &Logger{Prefix: "x"}},
	}

	db, err := Resolve[*Database]("Database", injections)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if db.DSN != "pg" {
		t.Fatalf("expected DSN pg, got %s", db.DSN)
	}
}

func TestDerive_SecondElement(t *testing.T) {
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

func TestDerive_NotFound(t *testing.T) {
	_, err := Resolve[*Database]("Missing", nil)
	if err == nil {
		t.Fatal("expected error for missing injection")
	}
}

func TestDerive_WrongType(t *testing.T) {
	injections := []*Injection{
		{Token: "Database", Instance: "not a database"},
	}
	_, err := Resolve[*Database]("Database", injections)
	if err == nil {
		t.Fatal("expected error for wrong type")
	}
}

func TestDerive_EmptySlice(t *testing.T) {
	_, err := Resolve[*Database]("X", []*Injection{})
	if err == nil {
		t.Fatal("expected error for empty injections")
	}
}

func TestDerive_NilInjectionReturnsError(t *testing.T) {
	_, err := Resolve[*Database]("Database", []*Injection{nil})
	if err == nil {
		t.Fatal("expected error for nil injection")
	}
}

// ---------------------------------------------------------------------------
// Resolve helper
// ---------------------------------------------------------------------------

func TestResolve_HappyPath(t *testing.T) {
	inj := &Injection{Token: "Logger", Instance: &Logger{Prefix: "ok"}}
	log, err := Resolve[*Logger]("Logger", Injections{inj})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if log.Prefix != "ok" {
		t.Fatalf("expected prefix ok, got %s", log.Prefix)
	}
}

func TestResolve_WrongType(t *testing.T) {
	inj := &Injection{Token: "Logger", Instance: "not-a-logger"}
	_, err := Resolve[*Logger]("Logger", Injections{inj})
	if err == nil {
		t.Fatal("expected error for wrong type")
	}
}

func TestResolve_NilInjectionReturnsError(t *testing.T) {
	_, err := Resolve[*Logger]("Logger", Injections{nil})
	if err == nil {
		t.Fatal("expected error for nil injection")
	}
}

func TestResolve_NilInstanceWrongTypeReturnsError(t *testing.T) {
	inj := &Injection{Token: "Logger", Instance: nil}
	_, err := Resolve[*Logger]("Logger", Injections{inj})
	if err == nil {
		t.Fatal("expected error for nil instance")
	}
}

func TestResolve_Interface(t *testing.T) {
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

func TestResolve_FromInjections(t *testing.T) {
	injections := Injections{
		{Token: "Logger", Instance: &Logger{Prefix: "ok"}},
	}

	log, err := Resolve[*Logger]("Logger", injections)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if log.Prefix != "ok" {
		t.Fatalf("expected prefix ok, got %s", log.Prefix)
	}
}

func TestInjections_Resolve(t *testing.T) {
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

func TestInjections_ResolveMissingTokenReportsScopeTokens(t *testing.T) {
	injections := Injections{
		{Token: "Logger", Instance: &Logger{}},
		{Token: "Database", Instance: &Database{}},
	}

	_, err := injections.Resolve("Cache")
	if err == nil {
		t.Fatal("expected missing injection error")
	}

	msg := err.Error()
	if !strings.Contains(msg, "injection Cache is missing in the scope: [Logger Database]") {
		t.Fatalf("expected scope tokens in error, got %q", msg)
	}
	if strings.Contains(msg, "0x") {
		t.Fatalf("error should not include injection pointer addresses, got %q", msg)
	}
}

func TestMustResolve_HappyPath(t *testing.T) {
	injections := Injections{
		{Token: "Logger", Instance: &Logger{Prefix: "ok"}},
	}

	log := MustResolve[*Logger]("Logger", injections)
	if log.Prefix != "ok" {
		t.Fatalf("expected prefix ok, got %s", log.Prefix)
	}
}

func TestMustResolve_PanicsOnError(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic for missing token")
		}
		if _, ok := r.(*DependencyError); !ok {
			t.Fatalf("expected DependencyError panic, got %T", r)
		}
	}()

	MustResolve[*Logger]("Logger", nil)
}

func TestInjections_MustResolve(t *testing.T) {
	want := &Logger{}
	injections := Injections{{Token: "Logger", Instance: want}}

	got := injections.MustResolve("Logger")
	if got != want {
		t.Fatal("expected MustResolve to return the matching instance")
	}
}

func TestInjections_MustResolvePanicsOnError(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic for missing token")
		}
		if _, ok := r.(*DependencyError); !ok {
			t.Fatalf("expected DependencyError panic, got %T", r)
		}
	}()

	Injections(nil).MustResolve("Logger")
}

// ---------------------------------------------------------------------------
// Require helper
// ---------------------------------------------------------------------------

func TestRequire_AllPresent(t *testing.T) {
	injections := []*Injection{
		{Token: "Logger", Instance: &Logger{}},
		{Token: "Database", Instance: &Database{}},
	}
	// should not panic
	Require(injections, "Logger", "Database")
}

func TestRequire_MissingToken_Panics(t *testing.T) {
	injections := []*Injection{
		{Token: "Logger", Instance: &Logger{}},
	}
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic for missing token")
		}
	}()
	Require(injections, "Logger", "Database")
}

func TestRequire_MissingTokenReportsScopeTokens(t *testing.T) {
	injections := Injections{
		{Token: "Logger", Instance: &Logger{}},
		{Token: "Database", Instance: &Database{}},
	}

	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic for missing token")
		}
		err, ok := r.(*DependencyError)
		if !ok {
			t.Fatalf("expected DependencyError panic, got %T", r)
		}

		msg := err.Error()
		if !strings.Contains(msg, "injection Cache is missing in the scope: [Logger Database]") {
			t.Fatalf("expected scope tokens in error, got %q", msg)
		}
		if strings.Contains(msg, "0x") {
			t.Fatalf("error should not include injection pointer addresses, got %q", msg)
		}
	}()

	injections.Require("Logger", "Cache")
}

func TestRequire_EmptyInjections_Panics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic when injections are empty")
		}
	}()
	Require(nil, "Logger")
}

func TestRequire_NilInjection_PanicsWithDependencyError(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic for nil injection")
		}
		if _, ok := r.(*DependencyError); !ok {
			t.Fatalf("expected DependencyError panic, got %T", r)
		}
	}()

	Require([]*Injection{nil}, "Logger")
}

func TestRequire_NoTokens_NoOp(t *testing.T) {
	// zero required tokens — must not panic even with empty injections
	Require(nil)
}

func TestInjections_Require(t *testing.T) {
	injections := Injections{
		{Token: "Logger", Instance: &Logger{}},
	}

	// should not panic
	injections.Require("Logger")
}
