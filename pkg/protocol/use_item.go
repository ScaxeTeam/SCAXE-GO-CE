package protocol

import (
	"encoding/binary"
	"fmt"

	"github.com/scaxe/scaxe-go/pkg/item"
)

type UseItemPacket struct {
	BasePacket
	X, Y, Z          int32
	Face             byte
	FX, FY, FZ       float32
	PosX, PosY, PosZ float32
	Slot             int32
	Item             item.Item
}

func init() {
	RegisterPacket(IDUseItem, func() DataPacket { return NewUseItemPacket() })
}

func NewUseItemPacket() *UseItemPacket {
	return &UseItemPacket{
		BasePacket: BasePacket{PacketID: IDUseItem},
	}
}

func (p *UseItemPacket) Name() string {
	return "UseItemPacket"
}

func (p *UseItemPacket) Encode(stream *BinaryStream) error {
	return nil
}

func (p *UseItemPacket) Decode(stream *BinaryStream) error {
	var err error
	p.X, err = stream.ReadInt()
	if err != nil {
		return err
	}
	p.Y, err = stream.ReadInt()
	if err != nil {
		return err
	}
	p.Z, err = stream.ReadInt()
	if err != nil {
		return err
	}

	p.Face, err = stream.ReadByte()
	if err != nil {
		return err
	}

	p.FX, err = stream.ReadFloat()
	if err != nil {
		return err
	}
	p.FY, err = stream.ReadFloat()
	if err != nil {
		return err
	}
	p.FZ, err = stream.ReadFloat()
	if err != nil {
		return err
	}

	p.PosX, err = stream.ReadFloat()
	if err != nil {
		return err
	}
	p.PosY, err = stream.ReadFloat()
	if err != nil {
		return err
	}
	p.PosZ, err = stream.ReadFloat()
	if err != nil {
		return err
	}

	remaining, err := stream.ReadRemaining()
	if err != nil {
		return err
	}
	p.Slot = -1
	itemPayload := remaining
	if len(remaining) >= 6 {
		slot := int32(binary.BigEndian.Uint32(remaining[:4]))
		if slot >= -1 && slot <= 44 {
			p.Slot = slot
			itemPayload = remaining[4:]
		}
	}

	itemStream := NewBinaryStreamFromBytes(itemPayload)
	p.Item, err = readSlot(itemStream)
	if err != nil {
		return err
	}
	if !itemStream.Feof() {
		return fmt.Errorf("UseItem slot has %d trailing bytes", itemStream.Len())
	}
	return nil
}

func readSlot(stream *BinaryStream) (item.Item, error) {
	return stream.ReadSlot()
}
