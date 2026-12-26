package protocol

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/scaxe/scaxe-go/pkg/item"
	"github.com/scaxe/scaxe-go/pkg/nbt"
)

func nbtIntegrationNamedEnchantedItem(id, meta, count int) item.Item {
	it := item.NewItem(id, meta, count)
	root := nbt.NewCompoundTag("")
	display := nbt.NewCompoundTag("display")
	display.Set(nbt.NewStringTag("Name", "NBT 之剑 \x00😀"))
	root.Set(display)

	enchantments := nbt.NewListTag("ench", nbt.TagCompound)
	enchantment := nbt.NewCompoundTag("")
	enchantment.Set(nbt.NewShortTag("id", 9))
	enchantment.Set(nbt.NewShortTag("lvl", 3))
	enchantments.Add(enchantment)
	root.Set(enchantments)
	it.SetNBT(root)
	return it
}

func requireNBTIntegrationItemEqual(t *testing.T, got, want item.Item) {
	t.Helper()
	if !got.EqualsExact(want) {
		t.Fatalf("item = %+v, want %+v", got, want)
	}
	if got.GetCustomName() != want.GetCustomName() {
		t.Fatalf("custom name = %q, want %q", got.GetCustomName(), want.GetCustomName())
	}
	if got.NBTData == nil || !nbt.Equal(got.NBTData, want.NBTData) {
		t.Fatalf("NBT = %v, want %v", got.NBTData, want.NBTData)
	}
}

func TestBinaryStreamAndroidSlotNBTRoundTrip(t *testing.T) {
	want := nbtIntegrationNamedEnchantedItem(276, 7, 1)
	stream := NewBinaryStream()
	if err := stream.WriteSlot(want); err != nil {
		t.Fatalf("WriteSlot failed: %v", err)
	}

	got, err := NewBinaryStreamFromBytes(stream.Bytes()).ReadSlot()
	if err != nil {
		t.Fatalf("ReadSlot failed: %v", err)
	}
	requireNBTIntegrationItemEqual(t, got, want)
}

func TestContainerSetSlotDecodesAndroidAnvilNamedRootFixture(t *testing.T) {
	// Android 0.14 铁砧改名结果的 71 字节 B7 形状：窗口结果槽、
	// 损坏钻石剑，以及名为 "tag" 的小端物品根标签。
	wire := []byte{
		IDContainerSetSlot,
		0x01,
		0x00, 0x02,
		0x00, 0x00,
		0x01, 0x14, 0x01, 0x03, 0xe8, 0x3a, 0x00,
		nbt.TagCompound, 0x03, 0x00, 't', 'a', 'g',
		nbt.TagCompound, 0x07, 0x00, 'd', 'i', 's', 'p', 'l', 'a', 'y',
		nbt.TagString, 0x04, 0x00, 'N', 'a', 'm', 'e',
		0x0e, 0x00, 'D', 'i', 'a', 'm', 'o', 'n', 'd', ' ', 'S', 'w', 'o', 'r', 'd', 'X',
		nbt.TagEnd,
		nbt.TagInt, 0x0a, 0x00, 'R', 'e', 'p', 'a', 'i', 'r', 'C', 'o', 's', 't',
		0x01, 0x00, 0x00, 0x00,
		nbt.TagEnd,
	}
	if len(wire) != 71 {
		t.Fatalf("Android anvil B7 fixture length = %d, want 71", len(wire))
	}

	packet := NewContainerSetSlotPacket(0, 0, item.Air())
	if err := packet.Decode(NewBinaryStreamFromBytes(wire[1:])); err != nil {
		t.Fatalf("decode Android anvil B7 fixture error = %v", err)
	}
	if packet.WindowID != 1 || packet.Slot != 2 || packet.HotbarSlot != 0 {
		t.Fatalf(
			"decoded Android anvil B7 coordinates = window %d slot %d hotbar %d, want 1/2/0",
			packet.WindowID,
			packet.Slot,
			packet.HotbarSlot,
		)
	}
	if packet.Item.ID != 276 || packet.Item.Meta != 1000 || packet.Item.Count != 1 {
		t.Fatalf("decoded Android anvil B7 item = %+v, want 276:1000 x1", packet.Item)
	}
	if packet.Item.NBTData == nil || packet.Item.NBTData.Name() != "" {
		t.Fatalf("decoded Android anvil root = %v, want normalized empty name", packet.Item.NBTData)
	}
	if got := packet.Item.GetCustomName(); got != "Diamond SwordX" {
		t.Fatalf("decoded Android anvil custom name = %q, want Diamond SwordX", got)
	}
	if got := packet.Item.NBTData.GetInt("RepairCost"); got != 1 {
		t.Fatalf("decoded Android anvil RepairCost = %d, want 1", got)
	}

	canonical := NewBinaryStream()
	if err := packet.Encode(canonical); err != nil {
		t.Fatalf("re-encode normalized Android anvil B7 error = %v", err)
	}
	if got := canonical.Bytes()[13:16]; !bytes.Equal(got, []byte{nbt.TagCompound, 0x00, 0x00}) {
		t.Fatalf("re-encoded Android item root prefix = % x, want empty root name", got)
	}
}

func TestBinaryStreamAndroidSlotReadsUnsignedNBTLength(t *testing.T) {
	const byteArrayLength = 40000
	want := item.NewItem(1, 0, 1)
	root := nbt.NewCompoundTag("")
	root.Set(nbt.NewByteArrayTag("large", bytes.Repeat([]byte{0x5a}, byteArrayLength)))
	want.SetNBT(root)

	stream := NewBinaryStream()
	if err := stream.WriteSlot(want); err != nil {
		t.Fatalf("WriteSlot failed: %v", err)
	}
	wire := stream.Bytes()
	if len(wire) < 7 {
		t.Fatalf("slot wire length = %d, want at least 7", len(wire))
	}
	nbtLength := binary.LittleEndian.Uint16(wire[5:7])
	if nbtLength <= 0x7fff {
		t.Fatalf("NBT length = %d, want unsigned-short value above 32767", nbtLength)
	}

	got, err := NewBinaryStreamFromBytes(wire).ReadSlot()
	if err != nil {
		t.Fatalf("ReadSlot failed for unsigned NBT length %d: %v", nbtLength, err)
	}
	if got.NBTData == nil {
		t.Fatal("round-tripped item lost NBT")
	}
	value := got.NBTData.GetByteArray("large")
	if len(value) != byteArrayLength || !bytes.Equal(value, bytes.Repeat([]byte{0x5a}, byteArrayLength)) {
		t.Fatalf("large byte array length/content mismatch: len=%d", len(value))
	}
}

func TestBinaryStreamAndroidSlotWriteRejectsInvalidFieldsAndNBT(t *testing.T) {
	tests := []struct {
		name string
		it   item.Item
		want string
	}{
		{
			name: "negative id",
			it:   item.Item{ID: -1, Meta: 0, Count: 1},
			want: "item id",
		},
		{
			name: "id above Android range",
			it:   item.Item{ID: 512, Meta: 0, Count: 1},
			want: "item id",
		},
		{
			name: "zero count on non-air id",
			it:   item.Item{ID: 1, Meta: 0, Count: 0},
			want: "item count",
		},
		{
			name: "count above unsigned byte",
			it:   item.Item{ID: 1, Meta: 0, Count: 256},
			want: "item count",
		},
		{
			name: "negative meta",
			it:   item.Item{ID: 1, Meta: -1, Count: 1},
			want: "item meta",
		},
		{
			name: "meta above signed short",
			it:   item.Item{ID: 1, Meta: 32768, Count: 1},
			want: "item meta",
		},
		{
			name: "malformed raw NBT",
			it:   item.Item{ID: 1, Meta: 0, Count: 1, RawNBT: []byte{nbt.TagCompound}},
			want: "NBT",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := NewBinaryStream().WriteSlot(test.it)
			if err == nil {
				t.Fatal("WriteSlot succeeded, want explicit error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("WriteSlot error = %q, want substring %q", err, test.want)
			}
		})
	}
}

func TestBinaryStreamAndroidSlotReadRejectsInvalidFieldsAndNBT(t *testing.T) {
	slot := func(id uint16, count byte, meta uint16, nbtData []byte) []byte {
		var wire bytes.Buffer
		_ = binary.Write(&wire, binary.BigEndian, id)
		_ = wire.WriteByte(count)
		_ = binary.Write(&wire, binary.BigEndian, meta)
		_ = binary.Write(&wire, binary.LittleEndian, uint16(len(nbtData)))
		_, _ = wire.Write(nbtData)
		return wire.Bytes()
	}

	tests := []struct {
		name string
		wire []byte
		want string
	}{
		{
			name: "negative id",
			wire: []byte{0xff, 0xff},
			want: "item id",
		},
		{
			name: "id above Android range",
			wire: slot(512, 1, 0, nil),
			want: "item id",
		},
		{
			name: "zero count",
			wire: slot(1, 0, 0, nil),
			want: "item count",
		},
		{
			name: "meta above signed short",
			wire: slot(1, 1, 0x8000, nil),
			want: "item meta",
		},
		{
			name: "malformed NBT",
			wire: slot(1, 1, 0, []byte{nbt.TagCompound}),
			want: "NBT",
		},
		{
			name: "truncated NBT",
			wire: func() []byte {
				wire := slot(1, 1, 0, []byte{nbt.TagCompound})
				binary.LittleEndian.PutUint16(wire[5:7], 2)
				return wire
			}(),
			want: "expected 2 bytes",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewBinaryStreamFromBytes(test.wire).ReadSlot()
			if err == nil {
				t.Fatal("ReadSlot succeeded, want explicit error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("ReadSlot error = %q, want substring %q", err, test.want)
			}
		})
	}
}

func TestMobEquipmentNBTRoundTripUsesCentralSlotCodec(t *testing.T) {
	want := nbtIntegrationNamedEnchantedItem(276, 4, 1)
	original := NewMobEquipmentPacket()
	original.EntityID = 1234
	original.Item = want
	original.Slot = 2
	original.SelectedSlot = 4

	stream := NewBinaryStream()
	if err := original.Encode(stream); err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	decoded := NewMobEquipmentPacket()
	if err := decoded.Decode(NewBinaryStreamFromBytes(stream.Bytes()[1:])); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if decoded.EntityID != original.EntityID || decoded.Slot != original.Slot || decoded.SelectedSlot != original.SelectedSlot {
		t.Fatalf("decoded equipment fields = %+v, want entity=%d slot=%d selected=%d",
			decoded, original.EntityID, original.Slot, original.SelectedSlot)
	}
	requireNBTIntegrationItemEqual(t, decoded.Item, want)
}

func TestMobArmorEquipmentNBTRoundTripUsesCentralSlotCodec(t *testing.T) {
	want := nbtIntegrationNamedEnchantedItem(298, 1, 1)
	stack := want.Clone()
	original := NewMobArmorEquipmentPacket()
	original.EntityID = 9876
	original.Slots[2] = ArmorItem{
		ID:    int16(want.ID),
		Count: int8(want.Count),
		Meta:  uint16(want.Meta),
		Stack: &stack,
	}

	stream := NewBinaryStream()
	if err := original.Encode(stream); err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	decoded := NewMobArmorEquipmentPacket()
	if err := decoded.Decode(NewBinaryStreamFromBytes(stream.Bytes()[1:])); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if decoded.EntityID != original.EntityID {
		t.Fatalf("entity id = %d, want %d", decoded.EntityID, original.EntityID)
	}
	if decoded.Slots[2].Stack == nil {
		t.Fatal("decoded armor slot lost full item stack")
	}
	requireNBTIntegrationItemEqual(t, *decoded.Slots[2].Stack, want)
	for _, index := range []int{0, 1, 3} {
		if decoded.Slots[index].Stack != nil || decoded.Slots[index].ID != 0 {
			t.Fatalf("armor slot %d = %+v, want air", index, decoded.Slots[index])
		}
	}
}

func TestUseItemDecodePreservesNBTThroughCentralSlotCodec(t *testing.T) {
	want := nbtIntegrationNamedEnchantedItem(276, 2, 1)
	stream := useItemBasePayload()
	stream.WriteInt(8)
	if err := stream.WriteSlot(want); err != nil {
		t.Fatalf("WriteSlot failed: %v", err)
	}

	decoded := NewUseItemPacket()
	if err := decoded.Decode(NewBinaryStreamFromBytes(stream.Bytes())); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if decoded.Slot != 8 {
		t.Fatalf("slot = %d, want 8", decoded.Slot)
	}
	requireNBTIntegrationItemEqual(t, decoded.Item, want)
}

func TestContainerSetSlotNBTRoundTripUsesCentralSlotCodec(t *testing.T) {
	want := nbtIntegrationNamedEnchantedItem(276, 6, 1)
	original := NewContainerSetSlotPacket(WindowIDInventory, 5, want)
	original.HotbarSlot = 5

	stream := NewBinaryStream()
	if err := original.Encode(stream); err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	decoded := NewContainerSetSlotPacket(0, 0, item.Air())
	if err := decoded.Decode(NewBinaryStreamFromBytes(stream.Bytes()[1:])); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if decoded.WindowID != original.WindowID || decoded.Slot != original.Slot || decoded.HotbarSlot != original.HotbarSlot {
		t.Fatalf("decoded slot fields = %+v, want window=%d slot=%d hotbar=%d",
			decoded, original.WindowID, original.Slot, original.HotbarSlot)
	}
	requireNBTIntegrationItemEqual(t, decoded.Item, want)
}

func TestCraftingEventDecodePreservesNBTThroughCentralSlotCodec(t *testing.T) {
	input := nbtIntegrationNamedEnchantedItem(276, 3, 1)
	output := nbtIntegrationNamedEnchantedItem(267, 5, 1)
	stream := NewBinaryStream()
	stream.WriteByte(4)
	stream.WriteInt(2)
	stream.WriteLong(11)
	stream.WriteLong(22)
	stream.WriteInt(1)
	if err := stream.WriteSlot(input); err != nil {
		t.Fatalf("write input slot failed: %v", err)
	}
	stream.WriteInt(1)
	if err := stream.WriteSlot(output); err != nil {
		t.Fatalf("write output slot failed: %v", err)
	}

	decoded := NewCraftingEventPacket()
	if err := decoded.Decode(NewBinaryStreamFromBytes(stream.Bytes())); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if decoded.WindowID != 4 || decoded.Type != 2 || decoded.UUID1 != 11 || decoded.UUID2 != 22 {
		t.Fatalf("decoded crafting fields = %+v", decoded)
	}
	if len(decoded.Input) != 1 || len(decoded.Output) != 1 {
		t.Fatalf("decoded crafting stack counts = input %d output %d", len(decoded.Input), len(decoded.Output))
	}
	requireNBTIntegrationItemEqual(t, decoded.Input[0], input)
	requireNBTIntegrationItemEqual(t, decoded.Output[0], output)
}

func TestCraftingEventDecodeRejectsImpossibleItemCounts(t *testing.T) {
	tests := []struct {
		name  string
		count int32
	}{
		{name: "负数", count: -1},
		{name: "超过剩余包体", count: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stream := NewBinaryStream()
			stream.WriteByte(0xff)
			stream.WriteInt(1)
			stream.WriteLong(0)
			stream.WriteLong(0)
			stream.WriteInt(test.count)
			// 两字节只可能容纳一个最短 air 槽；负数也必须在 make 前拒绝。
			stream.WriteBEUShort(0)

			decoded := NewCraftingEventPacket()
			if err := decoded.Decode(
				NewBinaryStreamFromBytes(stream.Bytes()),
			); err == nil {
				t.Fatalf("count %d unexpectedly decoded", test.count)
			}
		})
	}
}
