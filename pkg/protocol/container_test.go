package protocol

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/scaxe/scaxe-go/pkg/item"
)

func TestContainerSetContentCreativeUsesScaxeWindowAndTrailer(t *testing.T) {
	pkt := NewContainerSetContentPacket(WindowIDCreative, []item.Item{item.NewItem(66, 0, 1)})

	stream := NewBinaryStream()
	if err := pkt.Encode(stream); err != nil {
		t.Fatal(err)
	}
	data := stream.Bytes()

	if len(data) != 13 {
		t.Fatalf("encoded length = %d, want 13", len(data))
	}
	if data[0] != IDContainerSetContent {
		t.Fatalf("packet id = 0x%02x, want 0x%02x", data[0], IDContainerSetContent)
	}
	if data[1] != WindowIDCreative {
		t.Fatalf("window id = 0x%02x, want 0x%02x", data[1], WindowIDCreative)
	}
	if data[2] != 0 || data[3] != 1 {
		t.Fatalf("slot count bytes = %02x %02x, want 00 01", data[2], data[3])
	}
	if data[11] != 0 || data[12] != 0 {
		t.Fatalf("creative hotbar trailer = %02x %02x, want 00 00", data[11], data[12])
	}
}

func TestContainerSetSlotPacketPoolPreservesID(t *testing.T) {
	pkt := GetPacket(IDContainerSetSlot)
	if pkt == nil {
		t.Fatal("container set slot packet is not registered")
	}
	if pkt.ID() != IDContainerSetSlot {
		t.Fatalf("packet pool id = 0x%02x, want 0x%02x", pkt.ID(), IDContainerSetSlot)
	}
}

func TestDecodePacketsContainerSetSlotPreservesID(t *testing.T) {
	original := NewContainerSetSlotPacket(WindowIDInventory, 3, item.NewItem(260, 0, 1))
	original.HotbarSlot = 3

	stream := NewBinaryStream()
	if err := original.Encode(stream); err != nil {
		t.Fatal(err)
	}
	encoded := stream.Bytes()

	var batch bytes.Buffer
	if err := binary.Write(&batch, binary.BigEndian, uint32(len(encoded))); err != nil {
		t.Fatal(err)
	}
	if _, err := batch.Write(encoded); err != nil {
		t.Fatal(err)
	}

	packets, err := DecodePackets(batch.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(packets) != 1 {
		t.Fatalf("decoded packet count = %d, want 1", len(packets))
	}
	decoded, ok := packets[0].(*ContainerSetSlotPacket)
	if !ok {
		t.Fatalf("decoded packet type = %T, want *ContainerSetSlotPacket", packets[0])
	}
	if decoded.ID() != IDContainerSetSlot {
		t.Fatalf("decoded packet id = 0x%02x, want 0x%02x", decoded.ID(), IDContainerSetSlot)
	}
	if decoded.WindowID != WindowIDInventory || decoded.Slot != 3 || decoded.HotbarSlot != 3 {
		t.Fatalf("decoded slot fields = window %d slot %d hotbar %d, want 0 3 3",
			decoded.WindowID, decoded.Slot, decoded.HotbarSlot)
	}
	if decoded.Item.ID != 260 || decoded.Item.Count != 1 {
		t.Fatalf("decoded item = id %d count %d, want id 260 count 1", decoded.Item.ID, decoded.Item.Count)
	}
}
