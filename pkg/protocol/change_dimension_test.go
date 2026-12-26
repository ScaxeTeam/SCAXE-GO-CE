package protocol

import "testing"

func TestChangeDimensionPacketEncodesProtocol70Shape(t *testing.T) {
	pkt := NewChangeDimensionPacket()
	pkt.Dimension = DimensionNether
	pkt.X = 10
	pkt.Y = 64
	pkt.Z = 20
	pkt.Unknown = true

	stream := NewBinaryStream()
	if err := pkt.Encode(stream); err != nil {
		t.Fatalf("Encode failed: %v", err)
	}

	got := stream.Bytes()
	want := []byte{IDChangeDimension, DimensionNether, 1}
	if string(got) != string(want) {
		t.Fatalf("encoded ChangeDimension = %v, want %v", got, want)
	}
}
