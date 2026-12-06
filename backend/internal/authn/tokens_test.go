package authn

import (
	"strings"
	"testing"
)

func TestNewTokenReturnsADistinctPlaintextAndItsHash(t *testing.T) {
	first, firstHash, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken returned %v", err)
	}
	second, secondHash, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken returned %v", err)
	}

	if first == second {
		t.Fatal("two tokens must not repeat")
	}
	if firstHash == secondHash {
		t.Fatal("two tokens must not share a hash")
	}
	if firstHash != HashToken(first) {
		t.Error("the returned hash must be the digest of the returned plaintext")
	}
	if secondHash != HashToken(second) {
		t.Error("the returned hash must be the digest of the returned plaintext")
	}
}

func TestHashTokenIsStableAndHexEncoded(t *testing.T) {
	digest := HashToken("jellypick")
	if digest != HashToken("jellypick") {
		t.Fatal("hashing the same input must be stable")
	}
	if len(digest) != 64 {
		t.Errorf("digest length = %d, want 64 hexadecimal characters", len(digest))
	}
	if digest == HashToken("jellypicf") {
		t.Error("different inputs must not collide")
	}
}

func TestNewRecoveryCodeIsGroupedAndUnique(t *testing.T) {
	first, firstHash, err := NewRecoveryCode()
	if err != nil {
		t.Fatalf("NewRecoveryCode returned %v", err)
	}
	second, _, err := NewRecoveryCode()
	if err != nil {
		t.Fatalf("NewRecoveryCode returned %v", err)
	}

	if first == second {
		t.Fatal("two recovery codes must not repeat")
	}
	if firstHash != HashToken(first) {
		t.Error("the returned hash must be the digest of the returned code")
	}

	groups := strings.Split(first, "-")
	if len(groups) != 4 {
		t.Fatalf("code %q must hold four groups", first)
	}
	for _, group := range groups {
		if len(group) != recoveryCodeGroup {
			t.Errorf("group %q must hold %d symbols", group, recoveryCodeGroup)
		}
	}
}

func TestNewRecoveryCodeUsesOnlyTheAlphabet(t *testing.T) {
	code, _, err := NewRecoveryCode()
	if err != nil {
		t.Fatalf("NewRecoveryCode returned %v", err)
	}

	stripped := strings.ReplaceAll(code, "-", "")
	for _, symbol := range stripped {
		if !strings.ContainsRune(recoveryCodeAlphabet, symbol) {
			t.Errorf("code %q holds %q, which is outside the alphabet", code, symbol)
		}
	}
}

func TestNormalizeRecoveryCode(t *testing.T) {
	code, _, err := NewRecoveryCode()
	if err != nil {
		t.Fatalf("NewRecoveryCode returned %v", err)
	}

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "unchanged", input: code, want: code},
		{name: "lower case", input: strings.ToLower(code), want: code},
		{name: "surrounding space", input: "  " + code + "\n", want: code},
		{name: "no separators", input: strings.ReplaceAll(code, "-", ""), want: code},
		{name: "extra separators", input: strings.ReplaceAll(code, "-", " - "), want: code},
		{name: "empty", input: "   ", want: ""},
		{name: "nothing usable", input: "!!!@@@", want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := NormalizeRecoveryCode(test.input); got != test.want {
				t.Errorf("NormalizeRecoveryCode(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func TestNormalizeRecoveryCodeResolvesToTheStoredHash(t *testing.T) {
	code, hash, err := NewRecoveryCode()
	if err != nil {
		t.Fatalf("NewRecoveryCode returned %v", err)
	}

	typed := "  " + strings.ToLower(strings.ReplaceAll(code, "-", "")) + " "
	if got := HashToken(NormalizeRecoveryCode(typed)); got != hash {
		t.Error("a code typed by hand must resolve to the stored hash")
	}
}
