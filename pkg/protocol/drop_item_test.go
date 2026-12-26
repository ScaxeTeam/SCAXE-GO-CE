package protocol

import "testing"

func TestDropItemPacketRegistryPreservesID(t *testing.T) {
	pkt := GetPacket(IDDropItem)
	if pkt == nil {
		t.Fatal("GetPacket(IDDropItem) returned nil")
	}
	if pkt.ID() != IDDropItem {
		t.Fatalf("packet ID = 0x%02x, want 0x%02x", pkt.ID(), IDDropItem)
	}
}
