package protocol

import "testing"

func TestStartGameEncodeMatchesProtocol70Layout(t *testing.T) {
	pkt := NewStartGamePacket()
	pkt.Seed = 123
	pkt.Dimension = 0
	pkt.Generator = 1
	pkt.Gamemode = 0
	pkt.EntityID = 7
	pkt.RuntimeID = 999
	pkt.SpawnX = 10
	pkt.SpawnY = 64
	pkt.SpawnZ = -20
	pkt.X = 10.5
	pkt.Y = 65.5
	pkt.Z = -19.5
	pkt.LevelID = "world"

	stream := NewBinaryStream()
	if err := pkt.Encode(stream); err != nil {
		t.Fatal(err)
	}

	data := stream.Bytes()
	if len(data) != 56 {
		t.Fatalf("unexpected StartGame length: got %d", len(data))
	}
	if data[0] != IDStartGame {
		t.Fatalf("unexpected packet id: got 0x%02x", data[0])
	}

	in := NewBinaryStreamFromBytes(data[1:])
	if v, _ := in.ReadInt(); v != pkt.Seed {
		t.Fatalf("seed mismatch: got %d", v)
	}
	if v, _ := in.ReadByte(); v != pkt.Dimension {
		t.Fatalf("dimension mismatch: got %d", v)
	}
	if v, _ := in.ReadInt(); v != pkt.Generator {
		t.Fatalf("generator mismatch: got %d", v)
	}
	if v, _ := in.ReadInt(); v != pkt.Gamemode {
		t.Fatalf("gamemode mismatch: got %d", v)
	}
	if v, _ := in.ReadLong(); v != pkt.EntityID {
		t.Fatalf("entity id mismatch: got %d", v)
	}
	if v, _ := in.ReadInt(); v != pkt.SpawnX {
		t.Fatalf("spawn x mismatch: got %d", v)
	}
	if v, _ := in.ReadInt(); v != pkt.SpawnY {
		t.Fatalf("spawn y mismatch: got %d", v)
	}
	if v, _ := in.ReadInt(); v != pkt.SpawnZ {
		t.Fatalf("spawn z mismatch: got %d", v)
	}
}
