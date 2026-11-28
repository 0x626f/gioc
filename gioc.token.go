package gioc

import "reflect"

// CreateToken derives a Token from T, which must be a struct or a pointer to
// a struct. The token is package-qualified, and T and *T get distinct tokens:
// CreateToken[*Logger]() is "*example.com/app.Logger".
func CreateToken[T any]() Token {
	target := reflect.TypeFor[T]()

	prefix := ""
	if target.Kind() == reflect.Pointer {
		prefix = "*"
		target = target.Elem()
	}

	if target.Kind() != reflect.Struct || target.Name() == "" {
		panic(invalidTokenType(reflect.TypeFor[T]()))
	}

	return prefix + target.PkgPath() + "." + target.Name()
}
