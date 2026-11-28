package gioc

import "testing"

// ---------------------------------------------------------------------------
// CreateToken
// ---------------------------------------------------------------------------

func TestCreateToken_PointerToStruct(t *testing.T) {
	token := CreateToken[*Logger]()
	if token != "Logger" {
		t.Fatalf("expected Logger, got %s", token)
	}
}

func TestCreateToken_BareStruct(t *testing.T) {
	token := CreateToken[Logger]()
	if token != "Logger" {
		t.Fatalf("expected Logger, got %s", token)
	}
}

func TestCreateToken_InvalidType_Panics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic for non-struct pointer type")
		}
	}()
	CreateToken[*string]()
}

func TestCreateToken_NonStructValue_Panics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic for non-struct value type")
		}
	}()
	CreateToken[int]()
}

func TestCreateToken_InterfaceType_Panics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic for interface type")
		}
	}()
	CreateToken[error]()
}
