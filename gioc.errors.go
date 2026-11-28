package gioc

import (
	"fmt"
	"reflect"
	"strings"
)

// CircularInjectionError reports a module import cycle or a provider
// dependency cycle. It unwraps to ErrCircularModule or ErrCircularDependency.
type CircularInjectionError struct {
	kind error

	// Tokens is the cycle, starting and ending with the same node.
	Tokens []Token
}

func circularModule(tokens []Token) error {
	return &CircularInjectionError{kind: ErrCircularModule, Tokens: tokens}
}

func circularDependency(tokens []Token) error {
	return &CircularInjectionError{kind: ErrCircularDependency, Tokens: tokens}
}

// Error returns the formatted cycle.
func (err *CircularInjectionError) Error() string {
	return err.kind.Error() + ": " + strings.Join(err.Tokens, " -> ")
}

// Unwrap returns ErrCircularModule or ErrCircularDependency.
func (err *CircularInjectionError) Unwrap() error {
	return err.kind
}

func invalidTokenType(provided reflect.Type) error {
	return fmt.Errorf("%w: %v", ErrInvalidTokenType, provided)
}

func inModule(token Token, err error) error {
	return fmt.Errorf("%w in module %s", err, token)
}

func unknownModule(token Token) error {
	return fmt.Errorf("%w: %s", ErrUnknownModule, token)
}

func runFailed(err error) error {
	return fmt.Errorf("%w: %w", ErrContainerNotReady, err)
}

func duplicateModule(token Token) error {
	return fmt.Errorf("%w: %s", ErrDuplicateModule, token)
}

func duplicateProvider(token Token) error {
	return fmt.Errorf("%w: %s", ErrDuplicateProvider, token)
}

func providerAlreadyAssigned(token Token, current *Module, next *Module) error {
	return fmt.Errorf("%w: %s is in modules %s and %s", ErrProviderAlreadyAssigned, token, current.token, next.token)
}

func missingDependency(module *Module, provider IProvider, dependency Token) error {
	return fmt.Errorf("%w: %s requires %s, which is not visible from module %s", ErrMissingDependency, provider.Token(), dependency, module.token)
}

func missingConstructor(token Token) error {
	return fmt.Errorf("%w: %s", ErrMissingConstructor, token)
}

func constructionFailed(token Token, err error) error {
	return fmt.Errorf("gioc: create %s: %w", token, err)
}

func nilInjectionFrom(token Token) error {
	return fmt.Errorf("%w: provider %s created no injection", ErrNilInjection, token)
}

func providerNotFound(token Token, modules []*Module) error {
	tokens := make([]string, 0, len(modules))
	for _, module := range modules {
		tokens = append(tokens, module.token)
	}
	return fmt.Errorf("%w: %s in modules [%s]", ErrProviderNotFound, token, strings.Join(tokens, " "))
}

func missingInjection(token Token, injections Injections) error {
	tokens := make([]string, 0, len(injections))
	for _, injection := range injections {
		if injection == nil {
			tokens = append(tokens, "<nil>")
			continue
		}
		tokens = append(tokens, injection.Token)
	}
	return fmt.Errorf("%w: %s is not in the scope [%s]", ErrMissingInjection, token, strings.Join(tokens, " "))
}

func invalidInjectionType[T any](token Token, value any) error {
	return fmt.Errorf("%w: %s has type %T, not %v", ErrInvalidInjectionType, token, value, reflect.TypeFor[T]())
}
