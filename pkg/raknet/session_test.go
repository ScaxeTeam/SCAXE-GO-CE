package raknet

import (
	"net"
	"testing"
	"time"
)

func TestReliableBacklogObserverSeesACKThresholdCrossing(t *testing.T) {
	session := &Session{
		addr:            &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 19132},
		pendingReliable: make(map[uint32]*sentReliablePacket),
		lastResendScan:  time.Now(),
		receivedPackets: make(map[uint32]bool),
		splitPackets:    make(map[uint16]*splitPacketData),
	}
	for seq := uint32(0); seq < 256; seq++ {
		session.pendingReliable[seq] = &sentReliablePacket{sentAt: time.Now()}
	}

	changes := make(chan [2]int, 1)
	session.SetReliableBacklogObserver(func(previous, pending int) {
		changes <- [2]int{previous, pending}
	})
	session.handleACK([]byte{IDAcknowledge, 0, 1, 1, 0, 0, 0})

	select {
	case change := <-changes:
		if change != [2]int{256, 255} {
			t.Fatalf("ACK backlog change=%v，期望 [256 255]", change)
		}
	case <-time.After(time.Second):
		t.Fatal("等待 ACK backlog observer 超时")
	}
	if pending := session.PendingReliableCount(); pending != 255 {
		t.Fatalf("ACK 后 pending=%d，期望 255", pending)
	}
}

func TestInvalidatedSessionRejectsNewGamePacket(t *testing.T) {
	server := NewServer(":0")
	session := NewSession(
		server,
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 19133},
		1492,
		1,
	)
	session.invalidate()

	if session.SendPacket([]byte{1, 2, 3}) {
		t.Fatal("已失效 Session 接受了新的 game packet")
	}
	if pending := session.PendingReliableCount(); pending != 0 {
		t.Fatalf("已失效 Session 新增 pendingReliable=%d，期望 0", pending)
	}
}

func TestInvalidateWaitsForInFlightSplitSendAndClosesFence(t *testing.T) {
	server := NewServer(":0")
	session := NewSession(
		server,
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 19134},
		1492,
		1,
	)
	payload := make([]byte, 1<<20)
	sendDone := make(chan bool, 1)
	go func() {
		sendDone <- session.SendPacket(payload)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for session.PendingReliableCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if session.PendingReliableCount() == 0 {
		t.Fatal("大型分片发送没有进入可靠队列")
	}

	invalidateDone := make(chan struct{})
	go func() {
		session.invalidate()
		close(invalidateDone)
	}()
	select {
	case <-invalidateDone:
		t.Fatal("invalidate 没有等待在途分片跨过 outbound 栅栏")
	case <-time.After(10 * time.Millisecond):
	}

	select {
	case sent := <-sendDone:
		if !sent {
			t.Fatal("已取得 outbound 栅栏的在途发送被错误报告为未提交")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("等待大型分片发送完成超时")
	}
	select {
	case <-invalidateDone:
	case <-time.After(time.Second):
		t.Fatal("在途发送完成后 invalidate 仍未返回")
	}
	if pending := session.PendingReliableCount(); pending != 0 {
		t.Fatalf("invalidate 后 pendingReliable=%d，期望 0", pending)
	}
	if session.SendPacket([]byte{4, 5, 6}) {
		t.Fatal("outbound 栅栏关闭后仍接受新的 game packet")
	}
}
