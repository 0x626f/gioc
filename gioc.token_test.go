package gioc

import "testing"

// ---------------------------------------------------------------------------
// CreateToken
// ---------------------------------------------------------------------------

func TestCreateTokenPointerToStruct(t *testing.T) {
	token := CreateToken[*Logger]()
	if token != loggerToken {
		t.Fatalf("expected %s, got %s", loggerToken, token)
	}
}

func TestCreateTokenBareStruct(t *testing.T) {
	token := CreateToken[Logger]()
	if token != "github.com/0x626f/gioc.Logger" {
		t.Fatalf("expected github.com/0x626f/gioc.Logger, got %s", token)
	}
}

func TestCreateTokenRejectsTypesThatAreNotNamedStructs(t *testing.T) {
	tests := []struct {
		name   string
		create func() Token
	}{
		{"pointer to string", CreateToken[*string]},
		{"int", CreateToken[int]},
		{"interface", CreateToken[error]},
		{"anonymous struct", CreateToken[struct{ Name string }]},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			expectPanic(t, ErrInvalidTokenType, func() { test.create() })
		})
	}
}

func TestCreateTokenDistinguishesPointerAndValue(t *testing.T) {
	if CreateToken[Logger]() == CreateToken[*Logger]() {
		t.Fatalf("expected distinct tokens, both are %s", CreateToken[Logger]())
	}
}
