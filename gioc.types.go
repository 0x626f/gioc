package gioc

// Token identifies a provider or module.
type Token = string

// Tokenized exposes a Token.
type Tokenized interface {
	Token() Token
}

// NewToken returns token as a Token.
func NewToken(token string) Token {
	return Token(token)
}

// Scope controls provider instance reuse.
type Scope uint8

const (
	// Singleton reuses one instance.
	Singleton Scope = iota

	// Prototype creates a new instance per request.
	Prototype
)
