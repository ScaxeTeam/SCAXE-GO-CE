package raknet

import (
	"bytes"
	"encoding/binary"
	"net"
	"sync"
	"time"

	"github.com/scaxe/scaxe-go/pkg/logger"
)

type splitPacketData struct {
	splitCount uint32
	fragments  map[uint32][]byte
}

type sentReliablePacket struct {
	data        []byte
	sentAt      time.Time
	retransmits int
}

// ReliableBacklogObserverToken 标识一次可靠窗口观察者注册。
// 调用方只能使用注册时返回的 token 注销自己持有的观察者。
type ReliableBacklogObserverToken uint64

type Session struct {
	server    *Server
	addr      *net.UDPAddr
	mtu       uint16
	clientID  uint64
	connected bool
	closed    bool

	sendSeqNum    uint32
	receiveSeqNum uint32

	splitID      uint16
	messageIndex uint32
	orderIndex   uint32

	receivedPackets          map[uint32]bool
	ackQueue                 []uint32
	pendingReliable          map[uint32]*sentReliablePacket
	lastResendScan           time.Time
	reliableBacklogObserver  func(previous, pending int)
	reliableBacklogToken     ReliableBacklogObserverToken
	nextReliableBacklogToken ReliableBacklogObserverToken

	splitPackets map[uint16]*splitPacketData

	mu sync.Mutex
	// outboundMu 把“检查 closed -> 完整注册并发送一个 ordered 包”与
	// invalidate 串行化。只靠 pendingReliable 的 mu 不够：分片发送会多次
	// 进出 mu，旧 Session 可能在中途失效后又向同地址的新会话写数据。
	outboundMu sync.Mutex

	lastActivity time.Time
}

func NewSession(server *Server, addr *net.UDPAddr, mtu uint16, clientID uint64) *Session {
	if logger.IsDebugRaknetEnabled() {
		logger.DebugRaknet("raknet.NewSession", "address", addr.String(), "mtu", mtu, "clientID", clientID)
	}
	return &Session{
		server:          server,
		addr:            addr,
		mtu:             mtu,
		clientID:        clientID,
		receivedPackets: make(map[uint32]bool),
		pendingReliable: make(map[uint32]*sentReliablePacket),
		splitPackets:    make(map[uint16]*splitPacketData),
		// RakNet ordered streams are zero-based; starting at 1 makes the client
		// buffer every ordered game packet while it waits for order index 0.
		orderIndex:   0,
		lastActivity: time.Now(),
	}
}

func (s *Session) Address() string {
	return s.addr.String()
}

func (s *Session) handleDataPacket(data []byte) {
	if len(data) < 4 {
		return
	}
	// Android 0.14.3 会把合法 ConnectedPing 单独放进 Custom 数据包；若把
	// 该纯 RakNet 控制组也算作库存边界，它会抢先消耗活动容器唯一的相邻
	// 游戏组预算，使随后到达的精确来源被误判为缺失。除合法 ConnectedPing
	// 外，空 Custom、未完成分片、其他控制包和畸形/未知封装都保持原有收口，
	// 避免扩大本版行为面；该判断只增加常数时间布尔状态，不复制 payload。
	finalizeInventoryGroup := len(data) == 4
	defer func() {
		if finalizeInventoryGroup && s.server.OnPacketGroupEnd != nil {
			s.server.OnPacketGroupEnd(s)
		}
	}()

	s.lastActivity = time.Now()
	s.resendStaleReliables()

	seqNum := uint32(data[1]) | uint32(data[2])<<8 | uint32(data[3])<<16
	if logger.IsDebugRaknetEnabled() {
		logger.DebugRaknet("raknet.Session.handleDataPacket", "seqNum", seqNum, "size", len(data))
	}

	s.mu.Lock()
	s.ackQueue = append(s.ackQueue, seqNum)
	s.receivedPackets[seqNum] = true
	s.mu.Unlock()

	s.sendACK()

	offset := 4
	for offset < len(data) {
		encapsulated, newOffset := s.decodeEncapsulated(data, offset)
		if encapsulated == nil {
			finalizeInventoryGroup = true
			break
		}
		offset = newOffset

		if s.handleEncapsulatedPacket(encapsulated) {
			finalizeInventoryGroup = true
		}
	}
}

type encapsulatedPacket struct {
	reliability  byte
	hasSplit     bool
	splitCount   uint32
	splitID      uint16
	splitIndex   uint32
	messageIndex uint32
	orderIndex   uint32
	orderChannel byte
	payload      []byte
}

func (s *Session) decodeEncapsulated(data []byte, offset int) (*encapsulatedPacket, int) {
	if offset >= len(data) {
		return nil, offset
	}

	pkt := &encapsulatedPacket{}

	flags := data[offset]
	offset++

	pkt.reliability = (flags & 0xe0) >> 5
	pkt.hasSplit = (flags & 0x10) != 0

	if offset+2 > len(data) {
		return nil, offset
	}
	lengthBits := binary.BigEndian.Uint16(data[offset:])
	offset += 2
	length := int((lengthBits + 7) / 8)

	if pkt.reliability >= 2 && pkt.reliability <= 4 {

		if offset+3 > len(data) {
			return nil, offset
		}
		pkt.messageIndex = uint32(data[offset]) | uint32(data[offset+1])<<8 | uint32(data[offset+2])<<16
		offset += 3
	}

	if pkt.reliability == 1 || pkt.reliability == 3 || pkt.reliability == 4 {

		if offset+4 > len(data) {
			return nil, offset
		}
		pkt.orderIndex = uint32(data[offset]) | uint32(data[offset+1])<<8 | uint32(data[offset+2])<<16
		offset += 3
		pkt.orderChannel = data[offset]
		offset++
	}

	if pkt.hasSplit {
		if offset+10 > len(data) {
			return nil, offset
		}
		pkt.splitCount = binary.BigEndian.Uint32(data[offset:])
		offset += 4
		pkt.splitID = binary.BigEndian.Uint16(data[offset:])
		offset += 2
		pkt.splitIndex = binary.BigEndian.Uint32(data[offset:])
		offset += 4
	}

	if offset+length > len(data) {
		length = len(data) - offset
	}
	pkt.payload = make([]byte, length)
	copy(pkt.payload, data[offset:offset+length])
	offset += length

	if logger.IsDebugRaknetEnabled() {
		logger.DebugRaknet("raknet.decodeEncapsulated",
			"reliability", pkt.reliability,
			"hasSplit", pkt.hasSplit,
			"payloadSize", len(pkt.payload))
	}

	return pkt, offset
}

// handleEncapsulatedPacket 返回当前封装是否应计入库存事件组。只有长度严格
// 合法的 ConnectedPing 返回 false；其他路径继续返回 true，使本版只修复
// 已由 Android 实包证明的控制包穿插，不放宽未知或畸形流量。
func (s *Session) handleEncapsulatedPacket(pkt *encapsulatedPacket) bool {
	if len(pkt.payload) == 0 {
		return true
	}

	if pkt.hasSplit {
		reassembled := s.handleSplitPacket(pkt)
		if reassembled == nil {
			return true
		}

		pkt.payload = reassembled
	}

	packetID := pkt.payload[0]
	capture := logger.IsDebugRaknetEnabled()
	if capture {
		logger.DebugRaknet("raknet.handleEncapsulatedPacket", "innerPacketID", packetID, "payloadSize", len(pkt.payload))
	}

	switch packetID {
	case IDConnectedPing:
		s.handleConnectedPing(pkt.payload)
		return len(pkt.payload) != 9
	case IDConnectionRequest:
		s.handleConnectionRequest(pkt.payload)
		return true
	case IDNewIncomingConnection:
		s.handleNewIncomingConnection(pkt.payload)
		return true
	case IDDisconnectNotification:
		s.server.removeSession(s)
		return true
	case 0xfe:

		if s.server.OnPacket != nil {
			s.server.OnPacket(s, pkt.payload[1:])
		}
		return true
	case 0x8e:

		if s.server.OnPacket != nil {
			s.server.OnPacket(s, pkt.payload[1:])
		}
		return true
	default:

		if packetID >= 0x8f && packetID <= 0xcb {
			if s.server.OnPacket != nil {
				s.server.OnPacket(s, pkt.payload)
			}
			return true
		}
		if capture {
			logger.DebugRaknet("raknet.handleEncapsulatedPacket", "unhandled", packetID)
		}
		return true
	}
}

// 0.14.3 客户端严格要求 ConnectedPong 同时携带回显时间与服务端时间。
func (s *Session) handleConnectedPing(data []byte) {
	if len(data) != 9 {
		if logger.IsDebugRaknetEnabled() {
			logger.DebugRaknet("raknet.handleConnectedPing", "ignored", "invalid packet size", "size", len(data))
		}
		return
	}

	pingID := binary.BigEndian.Uint64(data[1:9])
	pong := make([]byte, 17)
	pong[0] = IDConnectedPong
	binary.BigEndian.PutUint64(pong[1:], pingID)
	binary.BigEndian.PutUint64(pong[9:], uint64(time.Now().UnixMilli()))
	if s.sendUnreliable(pong) && logger.IsDebugRaknetEnabled() {
		logger.DebugRaknet("raknet.handleConnectedPing", "sent", "ConnectedPong", "pingID", pingID)
	}
}

func (s *Session) handleSplitPacket(pkt *encapsulatedPacket) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	capture := logger.IsDebugRaknetEnabled()

	splitID := pkt.splitID
	splitIndex := pkt.splitIndex
	splitCount := pkt.splitCount

	if capture {
		logger.DebugRaknet("raknet.handleSplitPacket",
			"splitID", splitID,
			"splitIndex", splitIndex,
			"splitCount", splitCount,
			"fragmentSize", len(pkt.payload))
	}

	data, exists := s.splitPackets[splitID]
	if !exists {
		data = &splitPacketData{
			splitCount: splitCount,
			fragments:  make(map[uint32][]byte),
		}
		s.splitPackets[splitID] = data
	}

	data.fragments[splitIndex] = pkt.payload

	if uint32(len(data.fragments)) != data.splitCount {
		if capture {
			logger.DebugRaknet("raknet.handleSplitPacket",
				"status", "waiting for more fragments",
				"received", len(data.fragments),
				"total", data.splitCount)
		}
		return nil
	}

	if capture {
		logger.DebugRaknet("raknet.handleSplitPacket",
			"status", "all fragments received, reassembling",
			"splitID", splitID,
			"fragmentCount", data.splitCount)
	}

	totalSize := 0
	for i := uint32(0); i < data.splitCount; i++ {
		frag, ok := data.fragments[i]
		if !ok {
			logger.Error("raknet.handleSplitPacket", "error", "missing fragment", "index", i)
			delete(s.splitPackets, splitID)
			return nil
		}
		totalSize += len(frag)
	}

	result := make([]byte, 0, totalSize)
	for i := uint32(0); i < data.splitCount; i++ {
		result = append(result, data.fragments[i]...)
	}

	delete(s.splitPackets, splitID)

	if capture {
		logger.DebugRaknet("raknet.handleSplitPacket",
			"status", "reassembly complete",
			"totalSize", len(result))
	}

	return result
}

func (s *Session) handleConnectionRequest(data []byte) {
	if len(data) < 17 {
		return
	}

	clientID := binary.BigEndian.Uint64(data[1:9])
	sendPingTime := binary.BigEndian.Uint64(data[9:17])
	if logger.IsDebugRaknetEnabled() {
		logger.DebugRaknet("raknet.handleConnectionRequest", "clientID", clientID, "pingTime", sendPingTime)
	}

	buf := new(bytes.Buffer)
	buf.WriteByte(IDConnectionRequestAccepted)

	writeAddress(buf, s.addr)

	binary.Write(buf, binary.BigEndian, uint16(0))

	systemAddr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 19132}
	for i := 0; i < 10; i++ {
		writeAddress(buf, systemAddr)
	}

	binary.Write(buf, binary.BigEndian, sendPingTime)

	binary.Write(buf, binary.BigEndian, uint64(time.Now().UnixMilli()))

	s.sendReliable(buf.Bytes())
	if logger.IsDebugRaknetEnabled() {
		logger.DebugRaknet("raknet.handleConnectionRequest", "sent", "ConnectionRequestAccepted")
	}
}

func (s *Session) handleNewIncomingConnection(data []byte) {
	if logger.IsDebugRaknetEnabled() {
		logger.DebugRaknet("raknet.handleNewIncomingConnection", "address", s.addr.String())
	}
	if !s.server.connectSession(s) {
		if logger.IsDebugRaknetEnabled() {
			logger.DebugRaknet("raknet.handleNewIncomingConnection", "address", s.addr.String(), "ignored", "duplicate or stale session")
		}
		return
	}

	if s.server.OnConnect != nil {
		s.server.OnConnect(s)
	}
}

func (s *Session) handleACK(data []byte) {
	seqs, err := parseRakNetACKRecords(data)
	if err != nil {
		logger.Warn("raknet.Session.handleACK", "warning", "failed to parse ACK", "err", err, "size", len(data))
		return
	}

	removed := 0
	s.mu.Lock()
	previous := len(s.pendingReliable)
	for _, seqNum := range seqs {
		if _, ok := s.pendingReliable[seqNum]; ok {
			delete(s.pendingReliable, seqNum)
			removed++
		}
	}
	pending := len(s.pendingReliable)
	observer := s.reliableBacklogObserver
	observerToken := s.reliableBacklogToken
	s.mu.Unlock()

	s.notifyReliableBacklogObserver(observerToken, observer, previous, pending)
	if logger.IsDebugRaknetEnabled() {
		logger.DebugRaknet("raknet.Session.handleACK", "size", len(data), "records", len(seqs), "removed", removed, "pending", pending)
	}
	s.resendStaleReliables()
}

func (s *Session) handleNAK(data []byte) {
	seqs, err := parseRakNetACKRecords(data)
	if err != nil {
		logger.Warn("raknet.Session.handleNAK", "warning", "failed to parse NAK", "err", err, "size", len(data))
		return
	}

	now := time.Now()
	resends := make([][]byte, 0, len(seqs))
	missing := 0
	s.mu.Lock()
	for _, seqNum := range seqs {
		pkt, ok := s.pendingReliable[seqNum]
		if !ok {
			missing++
			continue
		}
		pkt.retransmits++
		pkt.sentAt = now
		resends = append(resends, append([]byte(nil), pkt.data...))
	}
	pending := len(s.pendingReliable)
	s.mu.Unlock()

	if len(resends) > 0 {
		s.outboundMu.Lock()
		if !s.isClosedLockedForOutbound() {
			for _, payload := range resends {
				s.server.SendTo(s.addr, payload)
			}
		}
		s.outboundMu.Unlock()
	}

	capture := logger.IsDebugRaknetEnabled()
	if capture {
		logger.DebugRaknet("raknet.Session.handleNAK", "size", len(data), "records", len(seqs), "resent", len(resends), "missing", missing, "pending", pending)
	}
	if (len(resends) > 0 || missing > 0) && logger.IsProxyDebugEnabled() {
		logger.ProxyDebug("--- RakNet NAK handled",
			"address", s.Address(),
			"requested", len(seqs),
			"resent", len(resends),
			"missing", missing,
			"pending", pending)
	}
	s.resendStaleReliables()
}

func (s *Session) sendACK() {
	s.mu.Lock()
	if len(s.ackQueue) == 0 {
		s.mu.Unlock()
		return
	}
	acks := s.ackQueue
	s.ackQueue = nil
	s.mu.Unlock()

	buf := new(bytes.Buffer)
	buf.WriteByte(IDAcknowledge)

	binary.Write(buf, binary.BigEndian, uint16(len(acks)))

	for _, seqNum := range acks {
		buf.WriteByte(1)

		buf.WriteByte(byte(seqNum))
		buf.WriteByte(byte(seqNum >> 8))
		buf.WriteByte(byte(seqNum >> 16))
	}

	s.outboundMu.Lock()
	defer s.outboundMu.Unlock()
	if s.isClosedLockedForOutbound() {
		return
	}
	s.server.SendTo(s.addr, buf.Bytes())
}

// sendUnreliable 与普通发送共用关闭栅栏，但不进入 pendingReliable。心跳响应
// 无需重传，也不能增加区块追帧使用的可靠队列压力。
func (s *Session) sendUnreliable(payload []byte) bool {
	if s == nil || s.server == nil || s.addr == nil || len(payload) == 0 || len(payload) > 8191 {
		return false
	}

	s.outboundMu.Lock()
	defer s.outboundMu.Unlock()
	if s.isClosedLockedForOutbound() {
		return false
	}

	s.mu.Lock()
	seqNum := s.sendSeqNum
	s.sendSeqNum++
	s.mu.Unlock()

	buf := new(bytes.Buffer)
	buf.WriteByte(0x84)
	buf.WriteByte(byte(seqNum))
	buf.WriteByte(byte(seqNum >> 8))
	buf.WriteByte(byte(seqNum >> 16))
	buf.WriteByte(0)
	binary.Write(buf, binary.BigEndian, uint16(len(payload)*8))
	buf.Write(payload)

	if err := s.server.SendTo(s.addr, buf.Bytes()); err != nil {
		if logger.IsDebugRaknetEnabled() {
			logger.DebugRaknet("raknet.sendUnreliable", "error", err)
		}
		return false
	}
	return true
}

func (s *Session) sendReliable(payload []byte) {
	s.outboundMu.Lock()
	defer s.outboundMu.Unlock()
	if s.isClosedLockedForOutbound() {
		return
	}
	s.sendReliableOutboundLocked(payload)
}

// sendReliableOutboundLocked 发送一个 reliable 包。调用方必须持有 outboundMu，
// 以保证 invalidate 返回后不会再有旧 Session 的 datagram 发往复用地址。
func (s *Session) sendReliableOutboundLocked(payload []byte) {
	maxPayloadSize := s.maxReliablePayloadSize()

	if len(payload) <= maxPayloadSize {

		s.sendsingleReliable(payload)
		return
	}

	s.mu.Lock()
	splitID := s.splitID
	s.splitID++
	s.mu.Unlock()

	totalLen := len(payload)
	splitCount := uint32((totalLen + maxPayloadSize - 1) / maxPayloadSize)

	if logger.IsDebugRaknetEnabled() {
		logger.DebugRaknet("raknet.sendReliable", "action", "splitting packet", "totalLen", totalLen, "splitID", splitID, "count", splitCount)
	}

	for i := uint32(0); i < splitCount; i++ {
		start := int(i) * maxPayloadSize
		end := start + maxPayloadSize
		if end > totalLen {
			end = totalLen
		}
		chunk := payload[start:end]

		s.sendSplitFragment(chunk, splitID, splitCount, i)
		if (i+1)%8 == 0 {
			time.Sleep(time.Millisecond)
		}
	}
}

// sendReliableOrderedOutboundLocked 与上面的 reliable 版本共享同一发送栅栏。
func (s *Session) sendReliableOrderedOutboundLocked(payload []byte) {
	maxPayloadSize := s.maxReliablePayloadSize()

	if len(payload) <= maxPayloadSize {
		s.sendsingleReliableOrdered(payload)
		return
	}

	s.mu.Lock()
	splitID := s.splitID
	s.splitID++
	orderIndex := s.orderIndex
	s.orderIndex++
	firstMsgIndex := s.messageIndex
	s.messageIndex++
	s.mu.Unlock()

	totalLen := len(payload)
	splitCount := uint32((totalLen + maxPayloadSize - 1) / maxPayloadSize)

	if logger.IsDebugRaknetEnabled() {
		logger.DebugRaknet("raknet.sendReliable", "action", "splitting packet", "totalLen", totalLen, "splitID", splitID, "count", splitCount)
	}

	for i := uint32(0); i < splitCount; i++ {
		start := int(i) * maxPayloadSize
		end := start + maxPayloadSize
		if end > totalLen {
			end = totalLen
		}
		chunk := payload[start:end]

		msgIndex := firstMsgIndex
		if i > 0 {
			s.mu.Lock()
			msgIndex = s.messageIndex
			s.messageIndex++
			s.mu.Unlock()
		}

		s.sendSplitFragmentOrdered(chunk, splitID, splitCount, i, orderIndex, msgIndex)
		if (i+1)%8 == 0 {
			time.Sleep(time.Millisecond)
		}
	}
}

func (s *Session) maxReliablePayloadSize() int {
	maxPayloadSize := int(s.mtu) - 64
	if maxPayloadSize <= 0 || maxPayloadSize > 1024 {
		maxPayloadSize = 1024
	}
	if maxPayloadSize < 512 {
		maxPayloadSize = 512
	}
	return maxPayloadSize
}

func (s *Session) sendsingleReliable(payload []byte) {
	s.mu.Lock()
	seqNum := s.sendSeqNum
	s.sendSeqNum++
	msgIndex := s.messageIndex
	s.messageIndex++
	s.mu.Unlock()

	buf := new(bytes.Buffer)

	buf.WriteByte(0x84)

	buf.WriteByte(byte(seqNum))
	buf.WriteByte(byte(seqNum >> 8))
	buf.WriteByte(byte(seqNum >> 16))

	buf.WriteByte(0x40)

	lengthBits := uint16(len(payload) * 8)
	binary.Write(buf, binary.BigEndian, lengthBits)

	buf.WriteByte(byte(msgIndex))
	buf.WriteByte(byte(msgIndex >> 8))
	buf.WriteByte(byte(msgIndex >> 16))

	buf.Write(payload)

	s.sendReliableDatagram(seqNum, buf.Bytes())

}

func (s *Session) sendsingleReliableOrdered(payload []byte) {
	s.mu.Lock()
	seqNum := s.sendSeqNum
	s.sendSeqNum++
	msgIndex := s.messageIndex
	s.messageIndex++
	orderIndex := s.orderIndex
	s.orderIndex++
	s.mu.Unlock()

	buf := new(bytes.Buffer)

	buf.WriteByte(0x84)

	buf.WriteByte(byte(seqNum))
	buf.WriteByte(byte(seqNum >> 8))
	buf.WriteByte(byte(seqNum >> 16))

	buf.WriteByte(0x60)

	lengthBits := uint16(len(payload) * 8)
	binary.Write(buf, binary.BigEndian, lengthBits)

	buf.WriteByte(byte(msgIndex))
	buf.WriteByte(byte(msgIndex >> 8))
	buf.WriteByte(byte(msgIndex >> 16))

	buf.WriteByte(byte(orderIndex))
	buf.WriteByte(byte(orderIndex >> 8))
	buf.WriteByte(byte(orderIndex >> 16))
	buf.WriteByte(0)

	buf.Write(payload)

	s.sendReliableDatagram(seqNum, buf.Bytes())

}

func (s *Session) sendSplitFragment(chunk []byte, splitID uint16, splitCount uint32, splitIndex uint32) {
	s.mu.Lock()
	seqNum := s.sendSeqNum
	s.sendSeqNum++
	msgIndex := s.messageIndex
	s.messageIndex++
	s.mu.Unlock()

	buf := new(bytes.Buffer)

	buf.WriteByte(0x84)

	buf.WriteByte(byte(seqNum))
	buf.WriteByte(byte(seqNum >> 8))
	buf.WriteByte(byte(seqNum >> 16))

	buf.WriteByte(0x50)

	lengthBits := uint16(len(chunk) * 8)
	binary.Write(buf, binary.BigEndian, lengthBits)

	buf.WriteByte(byte(msgIndex))
	buf.WriteByte(byte(msgIndex >> 8))
	buf.WriteByte(byte(msgIndex >> 16))

	binary.Write(buf, binary.BigEndian, splitCount)
	binary.Write(buf, binary.BigEndian, splitID)
	binary.Write(buf, binary.BigEndian, splitIndex)

	buf.Write(chunk)

	s.sendReliableDatagram(seqNum, buf.Bytes())
}

func (s *Session) sendSplitFragmentOrdered(chunk []byte, splitID uint16, splitCount uint32, splitIndex uint32, orderIndex uint32, msgIndex uint32) {
	s.mu.Lock()
	seqNum := s.sendSeqNum
	s.sendSeqNum++
	s.mu.Unlock()

	buf := new(bytes.Buffer)

	buf.WriteByte(0x84)

	buf.WriteByte(byte(seqNum))
	buf.WriteByte(byte(seqNum >> 8))
	buf.WriteByte(byte(seqNum >> 16))

	buf.WriteByte(0x70)

	lengthBits := uint16(len(chunk) * 8)
	binary.Write(buf, binary.BigEndian, lengthBits)

	buf.WriteByte(byte(msgIndex))
	buf.WriteByte(byte(msgIndex >> 8))
	buf.WriteByte(byte(msgIndex >> 16))

	buf.WriteByte(byte(orderIndex))
	buf.WriteByte(byte(orderIndex >> 8))
	buf.WriteByte(byte(orderIndex >> 16))
	buf.WriteByte(0)

	binary.Write(buf, binary.BigEndian, splitCount)
	binary.Write(buf, binary.BigEndian, splitID)
	binary.Write(buf, binary.BigEndian, splitIndex)

	buf.Write(chunk)

	s.sendReliableDatagram(seqNum, buf.Bytes())
}

func (s *Session) sendReliableDatagram(seqNum uint32, payload []byte) {
	data := append([]byte(nil), payload...)
	s.mu.Lock()
	s.pendingReliable[seqNum] = &sentReliablePacket{data: data, sentAt: time.Now()}
	s.mu.Unlock()

	s.server.SendTo(s.addr, data)
}

func (s *Session) resendStaleReliables() {
	now := time.Now()

	s.mu.Lock()
	if now.Sub(s.lastResendScan) < 500*time.Millisecond {
		s.mu.Unlock()
		return
	}
	s.lastResendScan = now
	previous := len(s.pendingReliable)

	resends := make([][]byte, 0)
	dropped := 0
	for seqNum, pkt := range s.pendingReliable {
		age := now.Sub(pkt.sentAt)
		if age > 30*time.Second || pkt.retransmits >= 8 {
			delete(s.pendingReliable, seqNum)
			dropped++
			continue
		}
		if age >= 1500*time.Millisecond {
			pkt.retransmits++
			pkt.sentAt = now
			resends = append(resends, append([]byte(nil), pkt.data...))
		}
	}
	pending := len(s.pendingReliable)
	observer := s.reliableBacklogObserver
	observerToken := s.reliableBacklogToken
	s.mu.Unlock()

	s.notifyReliableBacklogObserver(observerToken, observer, previous, pending)
	if len(resends) > 0 {
		s.outboundMu.Lock()
		if !s.isClosedLockedForOutbound() {
			for _, payload := range resends {
				s.server.SendTo(s.addr, payload)
			}
		}
		s.outboundMu.Unlock()
	}

	if len(resends) > 0 || dropped > 0 {
		logger.ProxyDebug("--- RakNet stale reliable scan",
			"address", s.Address(),
			"resent", len(resends),
			"dropped", dropped,
			"pending", pending)
	}
}

func (s *Session) PendingReliableCount() int {
	s.mu.Lock()
	pending := len(s.pendingReliable)
	s.mu.Unlock()
	return pending
}

func (s *Session) IsConnected() bool {
	s.mu.Lock()
	connected := s.connected && !s.closed
	s.mu.Unlock()
	return connected
}

// SetReliableBacklogObserver 注册可靠窗口变化通知并返回所有权 token。
// 回调总在 Session.mu 释放后执行；传入 nil 保留旧调用方的无条件注销语义。
func (s *Session) SetReliableBacklogObserver(observer func(previous, pending int)) ReliableBacklogObserverToken {
	s.mu.Lock()
	s.nextReliableBacklogToken++
	if s.nextReliableBacklogToken == 0 {
		s.nextReliableBacklogToken++
	}
	token := s.nextReliableBacklogToken
	s.reliableBacklogObserver = observer
	if observer == nil {
		s.reliableBacklogToken = 0
		token = 0
	} else {
		s.reliableBacklogToken = token
	}
	s.mu.Unlock()
	return token
}

// ClearReliableBacklogObserver 仅在 token 仍属于当前观察者时注销回调。
func (s *Session) ClearReliableBacklogObserver(token ReliableBacklogObserverToken) bool {
	if token == 0 {
		return false
	}

	s.mu.Lock()
	if s.reliableBacklogToken != token {
		s.mu.Unlock()
		return false
	}
	s.reliableBacklogObserver = nil
	s.reliableBacklogToken = 0
	s.mu.Unlock()
	return true
}

func (s *Session) notifyReliableBacklogObserver(
	token ReliableBacklogObserverToken,
	observer func(previous, pending int),
	previous int,
	pending int,
) {
	if token == 0 || observer == nil || pending == previous {
		return
	}

	// 回调前再次核对所有权，避免已替换的观察者收到滞后的 ACK 或清理通知。
	s.mu.Lock()
	current := s.reliableBacklogToken == token && s.reliableBacklogObserver != nil
	s.mu.Unlock()
	if !current {
		return
	}
	observer(previous, pending)
}

func (s *Session) invalidate() bool {
	s.outboundMu.Lock()
	defer s.outboundMu.Unlock()
	return s.invalidateOutboundLocked()
}

func (s *Session) invalidateOutboundLocked() bool {
	s.mu.Lock()
	wasConnected := s.connected
	s.connected = false
	s.closed = true
	s.pendingReliable = make(map[uint32]*sentReliablePacket)
	s.reliableBacklogObserver = nil
	s.reliableBacklogToken = 0
	s.mu.Unlock()
	return wasConnected
}

// isClosedLockedForOutbound 只能在持有 outboundMu 时调用。
func (s *Session) isClosedLockedForOutbound() bool {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	return closed
}

func (s *Session) WaitForReliableWindow(maxPending int, maxWait time.Duration) (int, bool) {
	if maxPending <= 0 {
		return s.PendingReliableCount(), true
	}

	deadline := time.Now().Add(maxWait)
	for {
		s.resendStaleReliables()

		s.mu.Lock()
		pending := len(s.pendingReliable)
		connected := s.connected
		s.mu.Unlock()

		if !connected {
			return pending, false
		}
		if pending <= maxPending {
			return pending, true
		}
		if maxWait > 0 && time.Now().After(deadline) {
			return pending, false
		}

		time.Sleep(10 * time.Millisecond)
	}
}

func parseRakNetACKRecords(data []byte) ([]uint32, error) {
	if len(data) < 3 {
		return nil, nil
	}
	count := int(binary.BigEndian.Uint16(data[1:3]))
	offset := 3
	seqs := make([]uint32, 0, count)
	for i := 0; i < count; i++ {
		if offset >= len(data) {
			return seqs, nil
		}
		recordType := data[offset]
		offset++
		if recordType == 0 {
			if offset+6 > len(data) {
				return seqs, nil
			}
			start := readTriadLE(data[offset : offset+3])
			offset += 3
			end := readTriadLE(data[offset : offset+3])
			offset += 3
			if end < start {
				continue
			}
			const maxExpandedRange = 8192
			for seq := start; seq <= end && int(seq-start) < maxExpandedRange; seq++ {
				seqs = append(seqs, seq)
			}
			continue
		}
		if offset+3 > len(data) {
			return seqs, nil
		}
		seqs = append(seqs, readTriadLE(data[offset:offset+3]))
		offset += 3
	}
	return seqs, nil
}

func readTriadLE(data []byte) uint32 {
	return uint32(data[0]) | uint32(data[1])<<8 | uint32(data[2])<<16
}

// SendPacket 在 Session 发送栅栏内提交一个 PE game packet。false 表示
// Session 已失效且没有开始提交；调用方可以安全地按未发送处理。
func (s *Session) SendPacket(data []byte) bool {
	wrapped := make([]byte, len(data)+1)
	wrapped[0] = 0x8e
	copy(wrapped[1:], data)
	s.outboundMu.Lock()
	defer s.outboundMu.Unlock()
	if s.isClosedLockedForOutbound() {
		return false
	}
	s.sendReliableOrderedOutboundLocked(wrapped)
	return true
}

func (s *Session) Close() {
	s.outboundMu.Lock()
	wasConnected := s.invalidateOutboundLocked()
	if wasConnected {
		// closed 已经阻止新的 game packet；这里在同一栅栏内发送一次最终断开。
		// removeSession 随后会再次清空 pending，因此不承诺可靠重传。
		s.sendReliableOutboundLocked([]byte{IDDisconnectNotification})
	}
	s.outboundMu.Unlock()
	s.server.removeSession(s)
}
