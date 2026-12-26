package protocol

import (
	"github.com/scaxe/scaxe-go/pkg/item"
	"github.com/scaxe/scaxe-go/pkg/logger"
)

func init() {
	RegisterPacket(IDMobArmorEquipment, func() DataPacket { return NewMobArmorEquipmentPacket() })
}

type ArmorItem struct {
	ID    int16
	Count int8
	Meta  uint16
	Stack *item.Item
}

type MobArmorEquipmentPacket struct {
	BasePacket
	EntityID int64
	Slots    [4]ArmorItem
}

func NewMobArmorEquipmentPacket() *MobArmorEquipmentPacket {
	return &MobArmorEquipmentPacket{
		BasePacket: BasePacket{PacketID: IDMobArmorEquipment},
	}
}

func (p *MobArmorEquipmentPacket) ID() byte {
	return IDMobArmorEquipment
}

func (p *MobArmorEquipmentPacket) Name() string {
	return "MobArmorEquipmentPacket"
}

func writeSlotItem(stream *BinaryStream, armor ArmorItem) error {
	stack := item.Air()
	if armor.Stack != nil {
		stack = armor.Stack.Clone()
	} else if armor.ID > 0 {
		stack = item.NewItem(int(armor.ID), int(armor.Meta), int(armor.Count))
	}
	return stream.WriteSlot(stack)
}

func readSlotItem(stream *BinaryStream) (ArmorItem, error) {
	stack, err := stream.ReadSlot()
	if err != nil {
		return ArmorItem{}, err
	}
	armor := ArmorItem{}
	if !stack.IsAir() {
		armor.ID = int16(stack.ID)
		armor.Count = int8(stack.Count)
		armor.Meta = uint16(stack.Meta)
		stackCopy := stack.Clone()
		armor.Stack = &stackCopy
	}
	return armor, nil
}

func (p *MobArmorEquipmentPacket) Encode(stream *BinaryStream) error {
	EncodeHeader(stream, p.ID())
	stream.WriteBELong(p.EntityID)
	for i := 0; i < 4; i++ {
		if err := writeSlotItem(stream, p.Slots[i]); err != nil {
			return err
		}
	}
	return nil
}

func (p *MobArmorEquipmentPacket) Decode(stream *BinaryStream) error {
	var err error
	p.EntityID, err = stream.ReadBELong()
	if err != nil {
		if logger.IsDebugPacketEnabled() {
			logger.DebugPacket("MobArmorEquipment: failed to read EntityID", "error", err)
		}
		return err
	}
	for i := 0; i < 4; i++ {
		p.Slots[i], err = readSlotItem(stream)
		if err != nil {
			return err
		}
	}
	return nil
}
