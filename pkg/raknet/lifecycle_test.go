package raknet

import (
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestReliableBacklogObserverRequiresCurrentOwner(t *testing.T) {
	server := NewServer(":0")
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 19132}
	session := NewSession(server, addr, 1492, 1)
	session.lastResendScan = time.Now()

	oldCalls := 0
	oldToken := session.SetReliableBacklogObserver(func(previous, pending int) {
		oldCalls++
	})
	session.mu.Lock()
	oldObserver := session.reliableBacklogObserver
	session.mu.Unlock()

	cleared := make(chan bool, 1)
	var currentToken ReliableBacklogObserverToken
	currentToken = session.SetReliableBacklogObserver(func(previous, pending int) {
		cleared <- session.ClearReliableBacklogObserver(currentToken)
	})

	if session.ClearReliableBacklogObserver(oldToken) {
		t.Fatal("旧 token 不应注销当前 observer")
	}
	session.notifyReliableBacklogObserver(oldToken, oldObserver, 2, 1)
	if oldCalls != 0 {
		t.Fatalf("过期 observer 被调用 %d 次，期望 0 次", oldCalls)
	}

	session.mu.Lock()
	session.pendingReliable[0] = &sentReliablePacket{sentAt: time.Now()}
	session.mu.Unlock()

	done := make(chan struct{})
	go func() {
		session.handleACK(singleACK(0))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("observer 回调疑似在 Session.mu 内执行")
	}
	select {
	case ok := <-cleared:
		if !ok {
			t.Fatal("当前 owner 应能在回调中注销 observer")
		}
	default:
		t.Fatal("当前 observer 未收到 ACK backlog 通知")
	}
}

func TestRemoveSessionRequiresExactIdentity(t *testing.T) {
	server := NewServer(":0")
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 19133}
	stale := NewSession(server, addr, 1492, 1)
	current := NewSession(server, addr, 1492, 2)

	server.sessions[addr.String()] = current
	disconnected := make([]*Session, 0, 1)
	server.OnDisconnect = func(session *Session) {
		disconnected = append(disconnected, session)
	}

	if server.removeSession(stale) {
		t.Fatal("旧 session 不应删除同地址的新 session")
	}
	if got := server.sessions[addr.String()]; got != current {
		t.Fatal("旧 session 删除请求改变了当前 session")
	}
	if len(disconnected) != 0 {
		t.Fatalf("旧 session 删除请求触发 OnDisconnect %d 次，期望 0 次", len(disconnected))
	}

	if !server.removeSession(current) {
		t.Fatal("当前 session 应被成功删除")
	}
	if _, exists := server.sessions[addr.String()]; exists {
		t.Fatal("当前 session 删除后仍留在 sessions map")
	}
	if len(disconnected) != 1 || disconnected[0] != current {
		t.Fatalf("OnDisconnect=%v，期望仅通知当前 session", disconnected)
	}
}

func TestOpenConnectionRequest2ReusesOrReplacesByClientGUID(t *testing.T) {
	server := NewServer(":0")
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 19134}
	firstGUID := uint64(0x1111222233334444)
	disconnected := make([]*Session, 0, 2)
	server.OnDisconnect = func(session *Session) {
		disconnected = append(disconnected, session)
		session.Close()
	}

	server.handleOpenConnectionRequest2(addr, openConnectionRequest2(1400, firstGUID))
	first := server.sessions[addr.String()]
	if first == nil {
		t.Fatal("首次 Request2 未创建 session")
	}

	// NIC 之前的 Request2 是握手重传，应复用原 session 和原 MTU。
	server.handleOpenConnectionRequest2(addr, openConnectionRequest2(1492, firstGUID))
	if got := server.sessions[addr.String()]; got != first {
		t.Fatal("未连接且同 clientGuid 的 Request2 应复用原 session")
	}
	if first.mtu != 1400 {
		t.Fatalf("复用 session 的 MTU=%d，期望保留 1400", first.mtu)
	}
	if len(disconnected) != 0 {
		t.Fatalf("握手重传时触发 OnDisconnect %d 次，期望 0 次", len(disconnected))
	}

	first.SetReliableBacklogObserver(func(previous, pending int) {})
	first.mu.Lock()
	first.connected = true
	first.pendingReliable[7] = &sentReliablePacket{sentAt: time.Now()}
	first.mu.Unlock()

	// 已连接后的同 GUID Request2 是新的连接尝试，不能复用到幂等 NIC 上。
	server.handleOpenConnectionRequest2(addr, openConnectionRequest2(1492, firstGUID))
	second := server.sessions[addr.String()]
	if second == nil || second == first {
		t.Fatal("已连接 session 收到新 Request2 时应创建替换 session")
	}
	if len(disconnected) != 1 || disconnected[0] != first {
		t.Fatalf("同 GUID 重连通知=%v，期望仅通知旧 session", disconnected)
	}

	secondGUID := uint64(0x5555666677778888)
	server.handleOpenConnectionRequest2(addr, openConnectionRequest2(1450, secondGUID))
	third := server.sessions[addr.String()]
	if third == nil || third == second {
		t.Fatal("不同 clientGuid 的 Request2 应创建替换 session")
	}
	if third.clientID != secondGUID {
		t.Fatalf("替换 session 的 clientGuid=%x，期望 %x", third.clientID, secondGUID)
	}
	if len(disconnected) != 2 || disconnected[1] != second {
		t.Fatalf("替换通知=%v，期望依次通知 first/second", disconnected)
	}

	first.mu.Lock()
	firstClosed := first.closed
	firstConnected := first.connected
	firstPending := len(first.pendingReliable)
	firstObserver := first.reliableBacklogObserver
	firstToken := first.reliableBacklogToken
	first.mu.Unlock()
	if !firstClosed || firstConnected || firstPending != 0 || firstObserver != nil || firstToken != 0 {
		t.Fatalf(
			"旧 session 未完全失效：closed=%v connected=%v pending=%d observer=%v token=%d",
			firstClosed,
			firstConnected,
			firstPending,
			firstObserver != nil,
			firstToken,
		)
	}
	if got := server.sessions[addr.String()]; got != third {
		t.Fatal("旧 owner 关闭旧 session 时误删了替换 session")
	}

	connects := make([]*Session, 0, 1)
	server.OnConnect = func(session *Session) {
		connects = append(connects, session)
	}
	server.handlePacket(addr, []byte{IDNewIncomingConnection})
	server.handlePacket(addr, []byte{IDNewIncomingConnection})
	if len(connects) != 1 || connects[0] != third {
		t.Fatalf("重复 NewIncomingConnection 触发 OnConnect %d 次，期望新 session 仅 1 次", len(connects))
	}
}

func singleACK(sequence uint32) []byte {
	return []byte{
		IDAcknowledge,
		0,
		1,
		1,
		byte(sequence),
		byte(sequence >> 8),
		byte(sequence >> 16),
	}
}

func openConnectionRequest2(mtu uint16, clientGUID uint64) []byte {
	data := make([]byte, 34)
	data[0] = IDOpenConnectionRequest2
	copy(data[1:17], RakNetMagic)
	data[17] = 4
	binary.BigEndian.PutUint16(data[24:26], mtu)
	binary.BigEndian.PutUint64(data[26:34], clientGUID)
	return data
}
