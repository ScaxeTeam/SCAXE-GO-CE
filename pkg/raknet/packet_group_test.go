package raknet

import (
	"encoding/binary"
	"net"
	"reflect"
	"testing"
)

func TestPacketGroupEndRunsAfterEveryEncapsulatedGamePacket(t *testing.T) {
	server := NewServer(":0")
	session := NewSession(
		server,
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 19132},
		1492,
		1,
	)

	events := make([]string, 0, 3)
	server.OnPacket = func(_ *Session, payload []byte) {
		events = append(events, "packet:"+string(payload))
	}
	server.OnPacketGroupEnd = func(got *Session) {
		if got != session {
			t.Fatalf("group callback session = %p, want %p", got, session)
		}
		events = append(events, "end")
	}

	group := []byte{IDCustom0, 7, 0, 0}
	group = append(group, encodeUnreliableGamePayload([]byte{0xfe, 'a'})...)
	group = append(group, encodeUnreliableGamePayload([]byte{0xfe, 'b'})...)
	session.handleDataPacket(group)

	want := []string{"packet:a", "packet:b", "end"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("callback order = %v, want %v", events, want)
	}
}

func TestPacketGroupEndSkipsConnectedPingControlGroup(t *testing.T) {
	server := NewServer(":0")
	session := NewSession(
		server,
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 19132},
		1492,
		1,
	)

	gamePackets := 0
	groupEnds := 0
	server.OnPacket = func(_ *Session, _ []byte) {
		gamePackets++
	}
	server.OnPacketGroupEnd = func(got *Session) {
		if got != session {
			t.Fatalf("group callback session = %p, want %p", got, session)
		}
		groupEnds++
	}

	ping := make([]byte, 9)
	ping[0] = IDConnectedPing
	binary.BigEndian.PutUint64(ping[1:], 0x0102030405060708)
	controlGroup := []byte{IDCustom0, 8, 0, 0}
	controlGroup = append(controlGroup, encodeUnreliableGamePayload(ping)...)
	session.handleDataPacket(controlGroup)

	if gamePackets != 0 {
		t.Fatalf("ConnectedPing delivered game packets=%d, want 0", gamePackets)
	}
	if groupEnds != 0 {
		t.Fatalf("ConnectedPing consumed game group boundaries=%d, want 0", groupEnds)
	}

	malformedPingGroup := []byte{IDCustom0, 9, 0, 0}
	malformedPingGroup = append(
		malformedPingGroup,
		encodeUnreliableGamePayload([]byte{IDConnectedPing})...,
	)
	session.handleDataPacket(malformedPingGroup)
	if gamePackets != 0 || groupEnds != 1 {
		t.Fatalf(
			"malformed control callbacks packets=%d ends=%d, want 0/1",
			gamePackets,
			groupEnds,
		)
	}

	gameGroup := []byte{IDCustom0, 10, 0, 0}
	gameGroup = append(gameGroup, encodeUnreliableGamePayload([]byte{0xfe, 'a'})...)
	session.handleDataPacket(gameGroup)
	if gamePackets != 1 || groupEnds != 2 {
		t.Fatalf(
			"game group callbacks packets=%d ends=%d, want 1/2",
			gamePackets,
			groupEnds,
		)
	}
}

func TestPacketGroupEndRunsAfterMalformedTail(t *testing.T) {
	server := NewServer(":0")
	session := NewSession(
		server,
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 19132},
		1492,
		1,
	)

	calls := 0
	server.OnPacketGroupEnd = func(got *Session) {
		if got != session {
			t.Fatalf("group callback session = %p, want %p", got, session)
		}
		calls++
	}

	// flags 后缺少 payload 位长字段，decodeEncapsulated 会安全停止；已经进入
	// 的 RakNet 数据组仍必须收口，不能把目标意图泄漏到下一份网络数据。
	session.handleDataPacket([]byte{IDCustom0, 8, 0, 0, 0})
	if calls != 1 {
		t.Fatalf("malformed group callback count=%d, want 1", calls)
	}
}

func encodeUnreliableGamePayload(payload []byte) []byte {
	encoded := make([]byte, 3, 3+len(payload))
	binary.BigEndian.PutUint16(encoded[1:], uint16(len(payload)*8))
	return append(encoded, payload...)
}
