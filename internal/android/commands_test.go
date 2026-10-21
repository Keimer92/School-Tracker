package android

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestToModifiedUTF8(t *testing.T) {
	casos := []struct {
		name string
		in   string
		want []byte
	}{
		{"ascii", "abc", []byte{'a', 'b', 'c'}},
		{"acentos", "ó", []byte{0xC3, 0xB3}},
		{"nul", "\x00", []byte{0xC0, 0x80}},
		{
			"emoji (surrogate pair)",
			"\U0001F600",
			[]byte{0xED, 0xA0, 0xBD, 0xED, 0xB8, 0x80},
		},
	}

	for _, c := range casos {
		t.Run(c.name, func(t *testing.T) {
			got := toModifiedUTF8(c.in)
			if string(got) != string(c.want) {
				t.Fatalf("toModifiedUTF8(%q) = % X, se esperaba % X", c.in, got, c.want)
			}
		})
	}
}

func TestFromModifiedUTF8(t *testing.T) {
	casos := []struct {
		in   []byte
		want string
	}{
		{[]byte("abc"), "abc"},
		{[]byte{0xC3, 0xB3}, "ó"},
		{[]byte{0xC0, 0x80}, "\x00"},
		{[]byte{0xED, 0xA0, 0xBD, 0xED, 0xB8, 0x80}, "\U0001F600"},
		// Surrogate suelto → rune de reemplazo.
		{[]byte{0xED, 0xA0, 0xBD}, "\uFFFD"},
	}

	for i, c := range casos {
		got := fromModifiedUTF8(c.in)
		if got != c.want {
			t.Fatalf("caso %d: fromModifiedUTF8(% X) = %q, se esperaba %q", i, c.in, got, c.want)
		}
	}
}

func TestRoundTripModifiedUTF8(t *testing.T) {
	for _, s := range []string{
		"", "hola", "acentuación española: ñáéíóú", "emoji \U0001F600\U0001F680",
		"json {\"ok\":true}", "nul\x00dentro",
	} {
		got := fromModifiedUTF8(toModifiedUTF8(s))
		if got != s {
			t.Fatalf("ida y vuelta fallida: %q → % X → %q", s, toModifiedUTF8(s), got)
		}
	}
}

func TestDecodeValue(t *testing.T) {
	casos := []struct {
		raw  string
		want string
	}{
		{`"hola"`, "hola"},
		{`""`, ""},
		{`[{"a":1}]`, `[{"a":1}]`},
		{`{"a":1}`, `{"a":1}`},
		{`null`, ""},
	}
	for _, c := range casos {
		got, err := decodeValue([]byte(c.raw))
		if err != nil {
			t.Fatalf("decodeValue(%s) falló: %v", c.raw, err)
		}
		if got != c.want {
			t.Fatalf("decodeValue(%s) = %q, se esperaba %q", c.raw, got, c.want)
		}
	}
}

// TestCallJavaRawSinAndroid comprueba que, fuera de Android, el puente
// devuelve un error explícito (y no un panic).
func TestCallJavaRawSinAndroid(t *testing.T) {
	_, err := callJavaRaw("cancelAlarm", "{}")
	if err == nil {
		t.Fatal("se esperaba un error en una plataforma sin Android")
	}
	if !strings.Contains(err.Error(), "Android") {
		t.Fatalf("el error debería mencionar Android: %v", err)
	}
}

func TestUTF8Valido(t *testing.T) {
	if !utf8.ValidString(fromModifiedUTF8(toModifiedUTF8("acentuación \U0001F600"))) {
		t.Fatal("la conversión no produce UTF-8 válido")
	}
}
