package protocol

import "testing"

func TestInteractDecodeConsumesPayloadOnly(t *testing.T) {
	stream := NewBinaryStream()
	stream.WriteByte(ActionLeftClick)
	stream.WriteLong(12345)

	pkt := NewInteractPacket()
	if err := pkt.Decode(NewBinaryStreamFromBytes(stream.Bytes())); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if pkt.Action != ActionLeftClick {
		t.Fatalf("action = %d, want %d", pkt.Action, ActionLeftClick)
	}
	if pkt.Target != 12345 {
		t.Fatalf("target = %d, want 12345", pkt.Target)
	}
}
