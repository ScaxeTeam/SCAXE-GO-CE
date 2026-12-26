package nbt

import (
	"fmt"
	"unicode/utf16"
	"unicode/utf8"
)

// encodeModifiedUTF8 对齐 Java DataOutput.writeUTF 使用的 UTF-16 code unit 编码。
func encodeModifiedUTF8(value string) ([]byte, error) {
	if !utf8.ValidString(value) {
		return nil, fmt.Errorf("string is not valid UTF-8")
	}
	units := utf16.Encode([]rune(value))
	out := make([]byte, 0, len(value))
	for _, unit := range units {
		switch {
		case unit == 0:
			out = append(out, 0xc0, 0x80)
		case unit <= 0x7f:
			out = append(out, byte(unit))
		case unit <= 0x7ff:
			out = append(out,
				0xc0|byte(unit>>6),
				0x80|byte(unit&0x3f),
			)
		default:
			out = append(out,
				0xe0|byte(unit>>12),
				0x80|byte((unit>>6)&0x3f),
				0x80|byte(unit&0x3f),
			)
		}
	}
	return out, nil
}

func decodeModifiedUTF8(data []byte) (string, error) {
	units := make([]uint16, 0, len(data))
	for offset := 0; offset < len(data); {
		first := data[offset]
		switch {
		case first <= 0x7f:
			units = append(units, uint16(first))
			offset++
		case first&0xe0 == 0xc0:
			if offset+1 >= len(data) {
				return "", fmt.Errorf("truncated Modified UTF-8 two-byte sequence at %d", offset)
			}
			second := data[offset+1]
			if second&0xc0 != 0x80 {
				return "", fmt.Errorf("invalid Modified UTF-8 continuation byte at %d", offset+1)
			}
			value := uint16(first&0x1f)<<6 | uint16(second&0x3f)
			if value < 0x80 && value != 0 {
				return "", fmt.Errorf("overlong Modified UTF-8 sequence at %d", offset)
			}
			units = append(units, value)
			offset += 2
		case first&0xf0 == 0xe0:
			if offset+2 >= len(data) {
				return "", fmt.Errorf("truncated Modified UTF-8 three-byte sequence at %d", offset)
			}
			second, third := data[offset+1], data[offset+2]
			if second&0xc0 != 0x80 || third&0xc0 != 0x80 {
				return "", fmt.Errorf("invalid Modified UTF-8 continuation byte at %d", offset)
			}
			value := uint16(first&0x0f)<<12 | uint16(second&0x3f)<<6 | uint16(third&0x3f)
			if value < 0x800 {
				return "", fmt.Errorf("overlong Modified UTF-8 sequence at %d", offset)
			}
			units = append(units, value)
			offset += 3
		default:
			return "", fmt.Errorf("invalid Modified UTF-8 leading byte 0x%02x at %d", first, offset)
		}
	}

	runes := make([]rune, 0, len(units))
	for index := 0; index < len(units); index++ {
		unit := units[index]
		switch {
		case unit >= 0xd800 && unit <= 0xdbff:
			if index+1 >= len(units) || units[index+1] < 0xdc00 || units[index+1] > 0xdfff {
				return "", fmt.Errorf("unpaired Modified UTF-8 high surrogate at unit %d", index)
			}
			runes = append(runes, utf16.DecodeRune(rune(unit), rune(units[index+1])))
			index++
		case unit >= 0xdc00 && unit <= 0xdfff:
			return "", fmt.Errorf("unpaired Modified UTF-8 low surrogate at unit %d", index)
		default:
			runes = append(runes, rune(unit))
		}
	}
	return string(runes), nil
}
