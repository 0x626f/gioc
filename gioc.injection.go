package gioc

// Injection stores a resolved instance with its token.
type Injection struct {
	Token    Token
	Instance any
}

// Injections is the dependency set passed to a factory constructor.
type Injections []*Injection

// Inject returns dependency tokens for a factory.
func Inject(injections ...Token) []Token {
	return injections
}

// Resolve returns token from injections as T.
func Resolve[T any](token Token, injections Injections) (T, error) {
	instance, err := injections.Resolve(token)
	if err != nil {
		var zero T
		return zero, err
	}
	return resolveInstance[T](token, instance)
}

// MustResolve returns token from injections as T or panics.
func MustResolve[T any](token Token, injections Injections) T {
	instance, err := Resolve[T](token, injections)
	if err != nil {
		panic(err)
	}
	return instance
}

func resolveInstance[T any](token Token, instance any) (T, error) {
	value, ok := instance.(T)
	if !ok {
		var zero T
		return zero, invalidInjectionType[T](token, instance)
	}
	return value, nil
}

// Resolve returns token from injections as any. Nil entries are skipped.
func (injections Injections) Resolve(token Token) (any, error) {
	for _, injection := range injections {
		if injection != nil && injection.Token == token {
			return injection.Instance, nil
		}
	}
	return nil, missingInjection(token, injections)
}

// MustResolve returns token from injections as any or panics.
func (injections Injections) MustResolve(token Token) any {
	instance, err := injections.Resolve(token)
	if err != nil {
		panic(err)
	}
	return instance
}

// Require panics if any token is missing from injections.
func (injections Injections) Require(tokens ...Token) {
	for _, token := range tokens {
		injections.MustResolve(token)
	}
}
