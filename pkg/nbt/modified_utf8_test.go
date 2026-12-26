package nbt

import (
	"bytes"
	"testing"
)

func TestModifiedUTF8KnownEncodings(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  []byte
	}{
		{name: "ASCII", value: "abc", want: []byte{'a', 'b', 'c'}},
		{name: "two-byte scalar", value: "¢", want: []byte{0xc2, 0xa2}},
		{name: "Chinese", value: "中文", want: []byte{0xe4, 0xb8, 0xad, 0xe6, 0x96, 0x87}},
		{name: "NUL", value: "\x00", want: []byte{0xc0, 0x80}},
		{name: "emoji surrogate pair", value: "😀", want: []byte{0xed, 0xa0, 0xbd, 0xed, 0xb8, 0x80}},
		{
			name:  "mixed",
			value: "A中\x00😀",
			want: []byte{
				'A',
				0xe4, 0xb8, 0xad,
				0xc0, 0x80,
				0xed, 0xa0, 0xbd,
				0xed, 0xb8, 0x80,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := encodeModifiedUTF8(test.value)
			if err != nil {
				t.Fatalf("encodeModifiedUTF8() error = %v", err)
			}
			if !bytes.Equal(encoded, test.want) {
				t.Fatalf("encodeModifiedUTF8() = % x, want % x", encoded, test.want)
			}
			decoded, err := decodeModifiedUTF8(encoded)
			if err != nil {
				t.Fatalf("decodeModifiedUTF8() error = %v", err)
			}
			if decoded != test.value {
				t.Fatalf("decodeModifiedUTF8() = %q, want %q", decoded, test.value)
			}
		})
	}
}

func TestModifiedUTF8RejectsInvalidGoUTF8(t *testing.T) {
	_, err := encodeModifiedUTF8(string([]byte{0xff, 0xfe}))
	requireCodecError(t, err, "not valid UTF-8")
}

func TestModifiedUTF8RejectsMalformedSequences(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{name: "truncated two-byte", data: []byte{0xc2}, want: "truncated"},
		{name: "bad two-byte continuation", data: []byte{0xc2, 0x20}, want: "continuation"},
		{name: "overlong non-NUL two-byte", data: []byte{0xc1, 0x81}, want: "overlong"},
		{name: "truncated three-byte", data: []byte{0xe4, 0xb8}, want: "truncated"},
		{name: "bad three-byte continuation", data: []byte{0xe4, 0x20, 0xad}, want: "continuation"},
		{name: "overlong three-byte", data: []byte{0xe0, 0x80, 0x80}, want: "overlong"},
		{name: "standalone continuation", data: []byte{0x80}, want: "leading byte"},
		{name: "standard UTF-8 four-byte emoji", data: []byte{0xf0, 0x9f, 0x98, 0x80}, want: "leading byte"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := decodeModifiedUTF8(test.data)
			requireCodecError(t, err, test.want)
		})
	}
}

func TestModifiedUTF8RejectsUnpairedSurrogates(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{name: "high surrogate only", data: []byte{0xed, 0xa0, 0x80}, want: "high surrogate"},
		{name: "low surrogate only", data: []byte{0xed, 0xb0, 0x80}, want: "low surrogate"},
		{name: "high surrogate followed by scalar", data: []byte{0xed, 0xa0, 0x80, 'A'}, want: "high surrogate"},
		{
			name: "two high surrogates",
			data: []byte{
				0xed, 0xa0, 0x80,
				0xed, 0xa0, 0x81,
			},
			want: "high surrogate",
		},
		{
			name: "low then high surrogate",
			data: []byte{
				0xed, 0xb0, 0x80,
				0xed, 0xa0, 0x80,
			},
			want: "low surrogate",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := decodeModifiedUTF8(test.data)
			requireCodecError(t, err, test.want)
		})
	}
}
