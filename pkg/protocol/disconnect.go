package protocol

import (
	"github.com/scaxe/scaxe-go/pkg/logger"
)

type DisconnectPacket struct {
	BasePacket
	HideDisconnectionScreen bool
	Message                 string
}

func NewDisconnectPacket() *DisconnectPacket {
	return &DisconnectPacket{
		BasePacket: BasePacket{PacketID: IDDisconnect},
	}
}

func (p *DisconnectPacket) Name() string {
	return "DisconnectPacket"
}

func (p *DisconnectPacket) Encode(stream *BinaryStream) error {
	if logger.IsDebugPacketEnabled() {
		logger.DebugPacket("DisconnectPacket.Encode",
			"messageBytes", len(p.Message),
			"hideScreen", p.HideDisconnectionScreen)
	}
	EncodeHeader(stream, p.ID())
	stream.WriteBool(p.HideDisconnectionScreen)
	if !p.HideDisconnectionScreen {
		stream.WriteString16(p.Message)
	}
	return nil
}

func (p *DisconnectPacket) Decode(stream *BinaryStream) error {
	var err error

	p.HideDisconnectionScreen, err = stream.ReadBool()
	if err != nil {
		logger.Error("DisconnectPacket.Decode", "error", err)
		return err
	}
	if !p.HideDisconnectionScreen {
		p.Message, err = stream.ReadString16()
		if err != nil {
			logger.Error("DisconnectPacket.Decode", "error", err)
			return err
		}
	}
	if logger.IsDebugPacketEnabled() {
		logger.DebugPacket("DisconnectPacket.Decode", "messageBytes", len(p.Message))
	}
	return nil
}

func init() {
	RegisterPacket(IDDisconnect, func() DataPacket { return NewDisconnectPacket() })
}
