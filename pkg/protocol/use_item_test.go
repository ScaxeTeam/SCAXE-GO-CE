package protocol

import "testing"

func TestUseItemDecodeProtocol60WithoutSlot(t *testing.T) {
	stream := useItemBasePayload()
	writeTestSlot(stream, 3, 2, 0)

	pkt := NewUseItemPacket()
	if err := pkt.Decode(NewBinaryStreamFromBytes(stream.Bytes())); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if pkt.Slot != -1 {
		t.Fatalf("slot = %d, want -1", pkt.Slot)
	}
	if pkt.Item.ID != 3 || pkt.Item.Count != 2 || pkt.Item.Meta != 0 {
		t.Fatalf("item = %+v, want id=3 count=2 meta=0", pkt.Item)
	}
}

func TestUseItemDecodeProtocol70WithSlot(t *testing.T) {
	stream := useItemBasePayload()
	stream.WriteInt(9)
	writeTestSlot(stream, 3, 2, 0)

	pkt := NewUseItemPacket()
	if err := pkt.Decode(NewBinaryStreamFromBytes(stream.Bytes())); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if pkt.Slot != 9 {
		t.Fatalf("slot = %d, want 9", pkt.Slot)
	}
	if pkt.Item.ID != 3 || pkt.Item.Count != 2 || pkt.Item.Meta != 0 {
		t.Fatalf("item = %+v, want id=3 count=2 meta=0", pkt.Item)
	}
}

func useItemBasePayload() *BinaryStream {
	stream := NewBinaryStream()
	stream.WriteInt(1)
	stream.WriteInt(64)
	stream.WriteInt(2)
	stream.WriteByte(1)
	stream.WriteFloat(0.5)
	stream.WriteFloat(1.0)
	stream.WriteFloat(0.5)
	stream.WriteFloat(1.5)
	stream.WriteFloat(65.62)
	stream.WriteFloat(2.5)
	return stream
}

func writeTestSlot(stream *BinaryStream, id int16, count byte, meta int16) {
	stream.WriteShort(id)
	stream.WriteByte(count)
	stream.WriteShort(meta)
	stream.WriteLShort(0)
}
