package gioc

import "errors"

// Module groups providers and imports. Registration errors are collected and
// reported by Container.Run. A module must not be changed after Run.
type Module struct {
	token     Token
	global    bool
	imports   []*Module
	providers []IProvider
	byToken   map[Token]IProvider
	err       error
}

// NewModule returns an empty module with token.
func NewModule(token Token) *Module {
	return &Module{token: token}
}

// Token returns the module token.
func (module *Module) Token() Token {
	return module.token
}

// Global makes this module's exported providers visible to every module in
// the container without an import. Its imports are not passed on.
func (module *Module) Global() *Module {
	module.global = true
	return module
}

// Import makes exported providers from modules visible here.
func (module *Module) Import(modules ...*Module) *Module {
	for _, imported := range modules {
		if imported == nil {
			module.fail(ErrNilModule)
			continue
		}
		module.imports = append(module.imports, imported)
	}
	return module
}

// Provide registers providers on this module. A token may be provided once
// per module.
func (module *Module) Provide(providers ...IProvider) *Module {
	for _, provider := range providers {
		if err := validateProvider(provider); err != nil {
			module.fail(err)
			continue
		}

		token := provider.Token()
		if _, ok := module.byToken[token]; ok {
			module.fail(duplicateProvider(token))
			continue
		}

		if module.byToken == nil {
			module.byToken = make(map[Token]IProvider)
		}
		module.byToken[token] = provider
		module.providers = append(module.providers, provider)
	}
	return module
}

func (module *Module) fail(err error) {
	module.err = errors.Join(module.err, inModule(module.token, err))
}

// lookup searches the module's own providers, then the exported providers of
// each direct import. It does not resolve transitive imports.
func (module *Module) lookup(token Token) IProvider {
	if provider, ok := module.byToken[token]; ok {
		return provider
	}

	for _, imported := range module.imports {
		if provider := imported.exported(token); provider != nil {
			return provider
		}
	}
	return nil
}

// exported returns the module's own provider for token when it is exported.
func (module *Module) exported(token Token) IProvider {
	if provider, ok := module.byToken[token]; ok && provider.Exportable() {
		return provider
	}
	return nil
}
