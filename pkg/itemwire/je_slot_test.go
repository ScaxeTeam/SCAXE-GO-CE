package itemwire

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/scaxe/scaxe-go/pkg/item"
	"github.com/scaxe/scaxe-go/pkg/nbt"
)

func TestJEItemNullAndEmptyCompoundAreDistinct(t *testing.T) {
	airWire := writeJEItemFixture(t, item.Air())
	if want := []byte{0xff, 0xff}; !bytes.Equal(airWire, want) {
		t.Fatalf("WriteJEItem(air) = % x, want % x", airWire, want)
	}

	noNBT := item.NewItem(1, 2, 3)
	noNBTWire := writeJEItemFixture(t, noNBT)
	wantNoNBT := []byte{0x00, 0x01, 0x03, 0x00, 0x02, 0xff, 0xff}
	if !bytes.Equal(noNBTWire, wantNoNBT) {
		t.Fatalf("WriteJEItem(no NBT) = % x, want % x", noNBTWire, wantNoNBT)
	}
	decodedNoNBT, err := ReadJEItem(bytes.NewReader(noNBTWire))
	if err != nil {
		t.Fatalf("ReadJEItem(no NBT) error = %v", err)
	}
	if decodedNoNBT.NBTData != nil || decodedNoNBT.HasNBT() {
		t.Fatal("JE NBT length -1 decoded as a present compound")
	}

	emptyNBT := item.NewItem(1, 2, 3)
	emptyNBT.SetNBT(nbt.NewCompoundTag(""))
	emptyWire := writeJEItemFixture(t, emptyNBT)
	if bytes.Equal(emptyWire, noNBTWire) {
		t.Fatal("empty CompoundTag collapsed to JE null NBT")
	}
	if len(emptyWire) <= 7 {
		t.Fatalf("WriteJEItem(empty compound) length = %d, want compressed body", len(emptyWire))
	}
	compressedLength := int(int16(binary.BigEndian.Uint16(emptyWire[5:7])))
	if compressedLength <= 0 || compressedLength != len(emptyWire)-7 {
		t.Fatalf("JE compressed NBT length = %d, body length = %d", compressedLength, len(emptyWire)-7)
	}

	decodedEmpty, err := ReadJEItem(bytes.NewReader(emptyWire))
	if err != nil {
		t.Fatalf("ReadJEItem(empty compound) error = %v", err)
	}
	if decodedEmpty.NBTData == nil || !decodedEmpty.HasNBT() {
		t.Fatal("JE empty CompoundTag lost its present-vs-null identity")
	}
	if decodedEmpty.NBTData.Count() != 0 {
		t.Fatalf("decoded empty compound count = %d, want 0", decodedEmpty.NBTData.Count())
	}
}

func TestReadJEItemNBTLengthSentinels(t *testing.T) {
	noNBT, err := ReadJEItem(bytes.NewReader(jeItemHeaderWithLength(-1)))
	if err != nil {
		t.Fatalf("ReadJEItem(length -1) error = %v", err)
	}
	if noNBT.NBTData != nil {
		t.Fatal("ReadJEItem(length -1) returned structured NBT")
	}

	for _, length := range []int16{0, -2, -32768} {
		t.Run(itemwireSignedLengthName(length), func(t *testing.T) {
			_, err := ReadJEItem(bytes.NewReader(jeItemHeaderWithLength(length)))
			requireItemwireError(t, err, "invalid JE 1.7.10 NBT length")
		})
	}
}

func TestReadJEItemRejectsEveryTruncation(t *testing.T) {
	it := item.NewItem(item.DIAMOND_SWORD, 7, 1)
	root := nbt.NewCompoundTag("")
	root.Set(nbt.NewStringTag("payload", "完整\x00😀"))
	it.SetNBT(root)
	wire := writeJEItemFixture(t, it)

	for cut := 0; cut < len(wire); cut++ {
		if _, err := ReadJEItem(bytes.NewReader(wire[:cut])); err == nil {
			t.Fatalf("ReadJEItem() accepted slot truncated to %d of %d bytes", cut, len(wire))
		}
	}
	if _, err := ReadJEItem(bytes.NewReader(wire)); err != nil {
		t.Fatalf("ReadJEItem(full slot) error = %v", err)
	}
}

func TestReadJEItemRejectsNBTWithoutAndroidWireRepresentation(t *testing.T) {
	oversizedPayload := nbt.NewCompoundTag("")
	oversizedPayload.Set(nbt.NewByteArrayTag("payload", make([]byte, MaxPENBTBytes+1)))

	oversizedString := nbt.NewCompoundTag("")
	oversizedString.Set(nbt.NewStringTag("text", string(bytes.Repeat([]byte{'x'}, 32767))))

	for name, root := range map[string]*nbt.CompoundTag{
		"payload": oversizedPayload,
		"string":  oversizedString,
	} {
		t.Run(name, func(t *testing.T) {
			compressed, err := EncodeJENBT(root)
			if err != nil {
				t.Fatalf("EncodeJENBT() fixture error = %v", err)
			}
			if len(compressed) > MaxJENBTBytes {
				t.Fatalf("fixture compressed length = %d, want a valid JE slot", len(compressed))
			}

			wire := jeItemHeaderWithLength(int16(len(compressed)))
			wire = append(wire, compressed...)
			_, err = ReadJEItem(bytes.NewReader(wire))
			requireItemwireError(t, err, "not representable on Android 0.14.3")
		})
	}
}

func TestJEItemRoundTripPreservesTreeRatherThanGzipBytes(t *testing.T) {
	it := item.NewItem(item.DIAMOND_SWORD, 12, 1)
	root := itemwireEnchantmentRoot("ench", 9)
	display := nbt.NewCompoundTag("display")
	display.Set(nbt.NewStringTag("Name", "\x00😀中文"))
	root.Set(display)
	root.Set(nbt.NewByteArrayTag("opaque", []byte{0, 1, 2, 255}))
	it.SetNBT(root)
	original := it.Clone()

	wire := writeJEItemFixture(t, it)
	decoded, err := ReadJEItem(bytes.NewReader(wire))
	if err != nil {
		t.Fatalf("ReadJEItem(WriteJEItem()) error = %v", err)
	}
	if decoded.ID != it.ID || decoded.Meta != it.Meta || decoded.Count != it.Count {
		t.Fatalf("decoded item fields = (%d,%d,%d), want (%d,%d,%d)",
			decoded.ID, decoded.Meta, decoded.Count, it.ID, it.Meta, it.Count)
	}
	requireItemwireNBTEqual(t, decoded.NBTData, root)
	if !it.EqualsExact(original) {
		t.Fatal("WriteJEItem() mutated the caller item")
	}
}

func TestWriteJEItemAcceptsLegacyRawNBT(t *testing.T) {
	root := nbt.NewCompoundTag("")
	root.Set(nbt.NewStringTag("legacy", "raw"))
	root.Set(nbt.NewIntTag("number", 123))
	raw, err := EncodePENBT(root)
	if err != nil {
		t.Fatalf("EncodePENBT() error = %v", err)
	}

	it := item.NewItem(1, 0, 1)
	it.RawNBT = append([]byte(nil), raw...)
	originalRaw := append([]byte(nil), it.RawNBT...)
	wire := writeJEItemFixture(t, it)
	if !bytes.Equal(it.RawNBT, originalRaw) || it.NBTData != nil {
		t.Fatal("WriteJEItem() mutated legacy RawNBT representation")
	}

	decoded, err := ReadJEItem(bytes.NewReader(wire))
	if err != nil {
		t.Fatalf("ReadJEItem(RawNBT wire) error = %v", err)
	}
	requireItemwireNBTEqual(t, decoded.NBTData, root)
	if len(decoded.RawNBT) != 0 {
		t.Fatal("ReadJEItem() returned both structured NBT and RawNBT")
	}

	ambiguous := it
	ambiguous.NBTData = root.Clone().(*nbt.CompoundTag)
	var out bytes.Buffer
	err = WriteJEItem(&out, ambiguous)
	requireItemwireError(t, err, "both structured and raw NBT")
}

func writeJEItemFixture(t *testing.T, it item.Item) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := WriteJEItem(&out, it); err != nil {
		t.Fatalf("WriteJEItem() error = %v", err)
	}
	return out.Bytes()
}

func jeItemHeaderWithLength(length int16) []byte {
	var out bytes.Buffer
	_ = binary.Write(&out, binary.BigEndian, int16(1))
	_ = binary.Write(&out, binary.BigEndian, int8(1))
	_ = binary.Write(&out, binary.BigEndian, int16(0))
	_ = binary.Write(&out, binary.BigEndian, length)
	return out.Bytes()
}

func itemwireSignedLengthName(length int16) string {
	if length == 0 {
		return "zero"
	}
	if length == -32768 {
		return "minimum"
	}
	return "negative"
}
