package raknet

import (
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestConnectedPingRepliesWithUnreliablePong(t *testing.T) {
	serverConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatalf("监听服务端 UDP 失败：%v", err)
	}
	defer serverConn.Close()

	clientConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatalf("监听客户端 UDP 失败：%v", err)
	}
	defer clientConn.Close()

	server := NewServer(":0")
	server.conn = serverConn
	session := NewSession(server, clientConn.LocalAddr().(*net.UDPAddr), 1492, 1)

	const pingID = uint64(0x0102030405060708)
	ping := make([]byte, 9)
	ping[0] = IDConnectedPing
	binary.BigEndian.PutUint64(ping[1:], pingID)
	beforePong := uint64(time.Now().UnixMilli())
	session.handleEncapsulatedPacket(&encapsulatedPacket{
		reliability: 0,
		payload:     ping,
	})
	afterPong := uint64(time.Now().UnixMilli())

	if err := clientConn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatalf("设置读取期限失败：%v", err)
	}
	datagram := make([]byte, 64)
	n, _, err := clientConn.ReadFromUDP(datagram)
	if err != nil {
		t.Fatalf("读取 ConnectedPong 失败：%v", err)
	}
	datagram = datagram[:n]

	if len(datagram) != 24 {
		t.Fatalf("ConnectedPong datagram 长度=%d，期望 24", len(datagram))
	}
	if datagram[0] != 0x84 {
		t.Fatalf("RakNet datagram ID=0x%02x，期望 0x84", datagram[0])
	}
	if got := readTriadLE(datagram[1:4]); got != 0 {
		t.Fatalf("首个发送序号=%d，期望 0", got)
	}
	if datagram[4] != 0 {
		t.Fatalf("ConnectedPong reliability flags=0x%02x，期望 unreliable", datagram[4])
	}
	if got := binary.BigEndian.Uint16(datagram[5:7]); got != 136 {
		t.Fatalf("ConnectedPong bit length=%d，期望 136", got)
	}
	if datagram[7] != IDConnectedPong {
		t.Fatalf("ConnectedPong ID=0x%02x，期望 0x%02x", datagram[7], IDConnectedPong)
	}
	if got := binary.BigEndian.Uint64(datagram[8:16]); got != pingID {
		t.Fatalf("ConnectedPong pingID=0x%x，期望 0x%x", got, pingID)
	}
	if got := binary.BigEndian.Uint64(datagram[16:24]); got < beforePong || got > afterPong {
		t.Fatalf("ConnectedPong server time=%d，不在 [%d, %d] 内", got, beforePong, afterPong)
	}
	if pending := session.PendingReliableCount(); pending != 0 {
		t.Fatalf("unreliable pong 写入 pendingReliable=%d，期望 0", pending)
	}
}

func TestConnectedPingRejectsMalformedLengths(t *testing.T) {
	server := NewServer(":0")
	session := NewSession(
		server,
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 19132},
		1492,
		1,
	)

	session.handleConnectedPing(make([]byte, 8))
	session.handleConnectedPing(make([]byte, 10))

	session.mu.Lock()
	sentDatagrams := session.sendSeqNum
	session.mu.Unlock()
	if sentDatagrams != 0 {
		t.Fatalf("畸形 ConnectedPing 发送了 %d 个响应，期望 0", sentDatagrams)
	}
}

func TestInvalidatedSessionRejectsConnectedPong(t *testing.T) {
	server := NewServer(":0")
	session := NewSession(
		server,
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 19133},
		1492,
		1,
	)
	session.invalidate()

	ping := make([]byte, 9)
	ping[0] = IDConnectedPing
	session.handleConnectedPing(ping)

	session.mu.Lock()
	sentDatagrams := session.sendSeqNum
	pending := len(session.pendingReliable)
	session.mu.Unlock()
	if sentDatagrams != 0 || pending != 0 {
		t.Fatalf(
			"失效 Session 发送心跳：datagrams=%d pendingReliable=%d，期望均为 0",
			sentDatagrams,
			pending,
		)
	}
}
