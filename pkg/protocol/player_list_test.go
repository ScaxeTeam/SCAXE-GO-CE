package protocol

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/hex"
	"io"
	"testing"

	"github.com/google/uuid"
)

func TestPlayerListRoundTripUsesProtocol70StringLayout(t *testing.T) {
	skinData := string(bytes.Repeat([]byte{0x12, 0x34, 0x56, 0x78}, 64*64))
	original := NewPlayerListPacket()
	original.Type = PlayerListTypeAdd
	original.Entries = []PlayerListEntry{{
		UUID:     "12345678-1234-5678-1234-567812345678",
		EntityID: 42,
		Username: "Steve",
		SkinName: "Standard_Steve",
		SkinData: skinData,
	}}

	stream := NewBinaryStream()
	if err := original.Encode(stream); err != nil {
		t.Fatalf("Encode failed: %v", err)
	}

	decoded := NewPlayerListPacket()
	if err := decoded.Decode(NewBinaryStreamFromBytes(stream.Bytes()[1:])); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if decoded.Type != original.Type || len(decoded.Entries) != 1 {
		t.Fatalf("decoded header = type %d entries %d", decoded.Type, len(decoded.Entries))
	}
	entry := decoded.Entries[0]
	if entry.EntityID != 42 || entry.Username != "Steve" || entry.SkinName != "Standard_Steve" || entry.SkinData != skinData {
		t.Fatalf("decoded entry = eid %d name %q skinName %q skinBytes %d",
			entry.EntityID, entry.Username, entry.SkinName, len(entry.SkinData))
	}
}

func TestRemotePlayerLogoutPacketsMatchObservedProtocol70Bytes(t *testing.T) {
	const (
		playerUUID = "3030a1ac-5d94-34c8-9e99-3ab798153907"
		entityID   = int64(7825)
	)

	parsed := uuid.MustParse(playerUUID)
	entityRemove := NewRemovePlayerPacket()
	entityRemove.EntityID = entityID
	entityRemove.UUID = parsed
	assertEncodedPacketHex(t, entityRemove,
		"970000000000001e913030a1ac5d9434c89e993ab798153907")

	listRemove := NewPlayerListPacket()
	listRemove.Type = PlayerListTypeRemove
	listRemove.Entries = []PlayerListEntry{{UUID: playerUUID}}
	assertEncodedPacketHex(t, listRemove,
		"c301000000013030a1ac5d9434c89e993ab798153907")
}

func TestRemotePlayerLogoutBatchKeepsOuterAndMemberOrder(t *testing.T) {
	const playerUUID = "3030a1ac-5d94-34c8-9e99-3ab798153907"
	listRemove := NewPlayerListPacket()
	listRemove.Type = PlayerListTypeRemove
	listRemove.Entries = []PlayerListEntry{{UUID: playerUUID}}
	entityRemove := NewRemovePlayerPacket()
	entityRemove.EntityID = 7825
	entityRemove.UUID = uuid.MustParse(playerUUID)

	payload, rawBytes, count, err := CreateBatchWithStats([]DataPacket{listRemove, entityRemove})
	if err != nil || count != 2 {
		t.Fatalf("CreateBatchWithStats count=%d err=%v，期望 2/nil", count, err)
	}
	batch := NewBatchPacket()
	batch.Payload = payload
	encoded := NewBinaryStream()
	if err := batch.Encode(encoded); err != nil {
		t.Fatalf("Batch Encode failed: %v", err)
	}
	wire := encoded.Bytes()
	if len(wire) < 5 || wire[0] != IDBatch {
		t.Fatalf("Batch 外层头=%x，期望 packet id 0x%02x", wire, IDBatch)
	}
	if got := int(binary.BigEndian.Uint32(wire[1:5])); got != len(payload) {
		t.Fatalf("Batch 外层长度=%d，期望 %d", got, len(payload))
	}

	reader, err := zlib.NewReader(bytes.NewReader(wire[5:]))
	if err != nil {
		t.Fatalf("Batch zlib reader failed: %v", err)
	}
	raw, err := io.ReadAll(reader)
	reader.Close()
	if err != nil {
		t.Fatalf("Batch zlib read failed: %v", err)
	}
	if len(raw) != rawBytes {
		t.Fatalf("Batch raw bytes=%d，期望 %d", len(raw), rawBytes)
	}

	wantMembers := []string{
		"c301000000013030a1ac5d9434c89e993ab798153907",
		"970000000000001e913030a1ac5d9434c89e993ab798153907",
	}
	offset := 0
	for i, wantHex := range wantMembers {
		if offset+4 > len(raw) {
			t.Fatalf("Batch 第 %d 个成员缺少 BE 长度", i)
		}
		length := int(binary.BigEndian.Uint32(raw[offset : offset+4]))
		offset += 4
		if offset+length > len(raw) {
			t.Fatalf("Batch 第 %d 个成员长度=%d 越界", i, length)
		}
		want, err := hex.DecodeString(wantHex)
		if err != nil {
			t.Fatalf("invalid member golden hex: %v", err)
		}
		if !bytes.Equal(raw[offset:offset+length], want) {
			t.Fatalf("Batch 第 %d 个成员=%x，期望 %x", i, raw[offset:offset+length], want)
		}
		offset += length
	}
	if offset != len(raw) {
		t.Fatalf("Batch 末尾多出 %d 字节", len(raw)-offset)
	}
}

func assertEncodedPacketHex(t *testing.T, packet DataPacket, wantHex string) {
	t.Helper()
	stream := NewBinaryStream()
	if err := packet.Encode(stream); err != nil {
		t.Fatalf("Encode %s failed: %v", packet.Name(), err)
	}
	want, err := hex.DecodeString(wantHex)
	if err != nil {
		t.Fatalf("invalid golden hex: %v", err)
	}
	if !bytes.Equal(stream.Bytes(), want) {
		t.Fatalf("%s bytes=%x，期望 %x", packet.Name(), stream.Bytes(), want)
	}
}
