package gioc

import (
	"errors"
	"sync"
	"testing"
)

var errSimulated = errors.New("simulated construction failure")

const (
	loggerToken   = "*github.com/0x626f/gioc.Logger"
	databaseToken = "*github.com/0x626f/gioc.Database"
)

type Logger struct{ Prefix string }
type Database struct{ DSN string }
type Cache struct{ Addr string }
type Config struct{ Env string }

type nonCachingSingletonProvider struct {
	token Token
	calls int
	mu    sync.Mutex
}

func (provider *nonCachingSingletonProvider) Token() Token {
	return provider.token
}

func (provider *nonCachingSingletonProvider) Injections() []Token {
	return nil
}

func (provider *nonCachingSingletonProvider) Create(Injections) (*Injection, error) {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	provider.calls++
	return &Injection{Token: provider.token, Instance: &Logger{Prefix: "custom"}}, nil
}

func (provider *nonCachingSingletonProvider) Exportable() bool {
	return false
}

func (provider *nonCachingSingletonProvider) Scope() Scope {
	return Singleton
}

func (provider *nonCachingSingletonProvider) Calls() int {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	return provider.calls
}

type UserService struct {
	Log *Logger
	DB  *Database
}

type OrderService struct {
	Users *UserService
	Cache *Cache
}

func mustRun(t *testing.T, c *Container) {
	t.Helper()
	if err := c.Run(); err != nil {
		t.Fatalf("container.Run: %v", err)
	}
}

type ServiceA struct{ B *ServiceB }
type ServiceB struct{ A *ServiceA }
type ServiceC struct{ Name string }
type ServiceD struct{ Name string }

type Counter struct{ N int }

type ReaderA struct{ Counter *Counter }
type ReaderB struct{ Counter *Counter }

type Registry struct{ Entries []string }
type LookupTable struct{ Data map[string]int }
type SliceConsumer struct{ Items []string }
type MapConsumer struct{ Table map[string]int }

type AppConfig struct {
	DSN      string
	LogLevel string
}

type DBPool struct {
	DSN string
}

type UserRepository struct {
	Pool   *DBPool
	Config *AppConfig
}

type UserController struct {
	Service *UserService
	Log     *Logger
}

func expectError(t *testing.T, err error, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("expected error %v, got %v", target, err)
	}
}

func expectPanic(t *testing.T, target error, call func()) {
	t.Helper()
	defer func() {
		t.Helper()
		recovered := recover()
		err, ok := recovered.(error)
		if !ok || !errors.Is(err, target) {
			t.Fatalf("expected panic with %v, got %v", target, recovered)
		}
	}()
	call()
}

type nilInjectionProvider struct{}

func (provider nilInjectionProvider) Token() Token                          { return "Nil" }
func (provider nilInjectionProvider) Injections() []Token                   { return nil }
func (provider nilInjectionProvider) Create(Injections) (*Injection, error) { return nil, nil }
func (provider nilInjectionProvider) Exportable() bool                      { return false }
func (provider nilInjectionProvider) Scope() Scope                          { return Singleton }
