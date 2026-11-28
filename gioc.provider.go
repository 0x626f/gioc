package gioc

import (
	"reflect"
	"slices"
)

// IProvider describes a value the container can create. The container caches
// Singleton results itself, so Create may build a new value on every call.
//
// The container uses providers as map keys, so an implementation must be
// comparable: implement it on a pointer type. Token, Injections, Exportable
// and Scope must return the same values for the provider's whole lifetime.
type IProvider interface {
	// Token returns the provider token.
	Token() Token

	// Injections returns dependency tokens required by Create. Callers must
	// not modify the returned slice.
	Injections() []Token

	// Create builds the provider value from resolved dependencies, given in
	// the order of Injections.
	Create(Injections) (*Injection, error)

	// Exportable reports whether importers can use this provider.
	Exportable() bool

	// Scope returns the provider lifecycle.
	Scope() Scope
}

// ValueProviderInjection provides an existing singleton value.
type ValueProviderInjection[T any] struct {
	token  Token
	export bool
	value  T
}

// ValueProvider returns a singleton provider for value. An empty token is
// derived with CreateToken[T].
func ValueProvider[T any](token Token, value T, exportable bool) *ValueProviderInjection[T] {
	if token == "" {
		token = CreateToken[T]()
	}
	return &ValueProviderInjection[T]{
		token:  token,
		export: exportable,
		value:  value,
	}
}

// Token returns the provider token.
func (provider *ValueProviderInjection[T]) Token() Token {
	return provider.token
}

// Injections returns nil: a value has no dependencies.
func (provider *ValueProviderInjection[T]) Injections() []Token {
	return nil
}

// Create returns the stored value as an Injection.
func (provider *ValueProviderInjection[T]) Create(Injections) (*Injection, error) {
	return &Injection{Token: provider.token, Instance: provider.value}, nil
}

// Exportable reports whether importers can use this provider.
func (provider *ValueProviderInjection[T]) Exportable() bool {
	return provider.export
}

// Scope returns Singleton.
func (provider *ValueProviderInjection[T]) Scope() Scope {
	return Singleton
}

// Constructor builds a value from its resolved dependencies, given in the
// order the factory injects them.
type Constructor[T any] func(Injections) (T, error)

// Factory defines how to build a provider value.
type Factory[T any] struct {
	// Injects lists constructor dependency tokens.
	Injects []Token

	// ValueScope selects Singleton or Prototype behavior.
	ValueScope Scope

	// Constructor builds the value from resolved dependencies. It is
	// required: Module.Provide records ErrMissingConstructor without it.
	Constructor Constructor[T]
}

// NewFactory returns a Factory.
func NewFactory[T any](injects []Token, valueScope Scope, constructor Constructor[T]) Factory[T] {
	return Factory[T]{
		Injects:     injects,
		ValueScope:  valueScope,
		Constructor: constructor,
	}
}

// FactoryProviderInjection provides values from a Factory.
type FactoryProviderInjection[T any] struct {
	token   Token
	export  bool
	factory Factory[T]
}

// FactoryProvider returns a provider backed by factory. An empty token is
// derived with CreateToken[T]. The factory's Injects are copied.
func FactoryProvider[T any](token Token, factory Factory[T], exportable bool) *FactoryProviderInjection[T] {
	if token == "" {
		token = CreateToken[T]()
	}
	factory.Injects = slices.Clone(factory.Injects)
	return &FactoryProviderInjection[T]{
		token:   token,
		export:  exportable,
		factory: factory,
	}
}

// Token returns the provider token.
func (provider *FactoryProviderInjection[T]) Token() Token {
	return provider.token
}

// Injections returns the factory dependency tokens.
func (provider *FactoryProviderInjection[T]) Injections() []Token {
	return provider.factory.Injects
}

// Create calls the factory constructor.
func (provider *FactoryProviderInjection[T]) Create(injections Injections) (*Injection, error) {
	if err := provider.validate(); err != nil {
		return nil, err
	}

	instance, err := provider.factory.Constructor(injections)
	if err != nil {
		return nil, err
	}
	return &Injection{Token: provider.token, Instance: instance}, nil
}

// Exportable reports whether importers can use this provider.
func (provider *FactoryProviderInjection[T]) Exportable() bool {
	return provider.export
}

// Scope returns the configured lifecycle.
func (provider *FactoryProviderInjection[T]) Scope() Scope {
	return provider.factory.ValueScope
}

func (provider *FactoryProviderInjection[T]) validate() error {
	if provider.factory.Constructor == nil {
		return missingConstructor(provider.token)
	}
	return nil
}

// validateProvider rejects nil providers, including typed nil pointers, and
// runs a provider's own validation when it has one.
func validateProvider(provider IProvider) error {
	if provider == nil {
		return ErrNilProvider
	}
	if value := reflect.ValueOf(provider); value.Kind() == reflect.Pointer && value.IsNil() {
		return ErrNilProvider
	}
	if validator, ok := provider.(interface{ validate() error }); ok {
		return validator.validate()
	}
	return nil
}
