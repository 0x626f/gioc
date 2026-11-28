package gioc

import "errors"

// Token identifies a provider or module.
type Token = string

// Tokenized exposes a Token.
type Tokenized interface {
	Token() Token
}

// Scope controls provider instance reuse.
type Scope uint8

const (
	// Singleton reuses one instance per container.
	Singleton Scope = iota

	// Prototype creates a new instance per request.
	Prototype
)

// Sentinel errors. Errors returned by this package wrap one of them; match
// with errors.Is.
var (
	ErrNilModule               = errors.New("gioc: module is nil")
	ErrNilProvider             = errors.New("gioc: provider is nil")
	ErrNilInjection            = errors.New("gioc: injection is nil")
	ErrInvalidTokenType        = errors.New("gioc: token cannot be derived from type")
	ErrDuplicateModule         = errors.New("gioc: duplicate module token")
	ErrDuplicateProvider       = errors.New("gioc: duplicate provider token")
	ErrProviderAlreadyAssigned = errors.New("gioc: provider is assigned to more than one module")
	ErrCircularModule          = errors.New("gioc: circular module import")
	ErrCircularDependency      = errors.New("gioc: circular dependency")
	ErrMissingDependency       = errors.New("gioc: missing dependency")
	ErrMissingInjection        = errors.New("gioc: missing injection")
	ErrProviderNotFound        = errors.New("gioc: provider not found")
	ErrInvalidInjectionType    = errors.New("gioc: invalid injection type")
	ErrMissingConstructor      = errors.New("gioc: factory constructor is missing")
	ErrRegistrationClosed      = errors.New("gioc: modules cannot be added after Run")
	ErrContainerNotReady       = errors.New("gioc: container has not run successfully")
	ErrUnknownModule           = errors.New("gioc: module is not registered in the container")
)
