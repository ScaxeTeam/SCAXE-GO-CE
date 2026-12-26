package protocol

import (
	"bytes"
	"testing"
)

func TestCraftingDataEnchantListUsesAndroid014String16(t *testing.T) {
	packet := NewCraftingDataPacket()
	packet.AddEnchantList(EnchantmentList{
		Entries: []EnchantmentEntry{
			{
				Cost: 7,
				Enchantments: []EnchantData{
					{ID: 9, Level: 2},
				},
				RandomName: "abc",
			},
		},
	})

	if len(packet.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(packet.Entries))
	}
	want := []byte{
		0x01,
		0x00, 0x00, 0x00, 0x07,
		0x01,
		0x00, 0x00, 0x00, 0x09,
		0x00, 0x00, 0x00, 0x02,
		0x00, 0x03, 'a', 'b', 'c',
	}
	if !bytes.Equal(packet.Entries[0].Data, want) {
		t.Fatalf(
			"enchant entry wire = %x, want Android 0.14 String16 wire %x",
			packet.Entries[0].Data,
			want,
		)
	}
}
