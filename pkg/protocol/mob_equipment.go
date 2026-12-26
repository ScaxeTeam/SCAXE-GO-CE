package protocol

import (
	"github.com/scaxe/scaxe-go/pkg/item"
	"github.com/scaxe/scaxe-go/pkg/logger"
)

func init() {
	RegisterPacket(IDMobEquipment, func() DataPacket { return NewMobEquipmentPacket() })
}

type MobEquipmentPacket struct {
	BasePacket
	EntityID  int64
	ItemID    int16
	ItemCount int8
	ItemMeta  uint16
	// Item 是完整的 Android 0.14.3 槽物品。旧字段保留给现有调用方；
	// Decode 会同步填写两种表示，Encode 在 Item 非空气时优先使用它。
	Item         item.Item
	Slot         uint8
	SelectedSlot uint8
}

func NewMobEquipmentPacket() *MobEquipmentPacket {
	return &MobEquipmentPacket{
		BasePacket: BasePacket{PacketID: IDMobEquipment},
	}
}

func (p *MobEquipmentPacket) ID() byte {
	return IDMobEquipment
}

func (p *MobEquipmentPacket) Name() string {
	return "MobEquipmentPacket"
}

func (p *MobEquipmentPacket) Encode(stream *BinaryStream) error {
	EncodeHeader(stream, p.ID())

	stream.WriteBELong(p.EntityID)

	it := p.Item
	if it.ID == 0 && !it.HasNBT() && p.ItemID > 0 {
		it = item.NewItem(int(p.ItemID), int(p.ItemMeta), int(p.ItemCount))
	}
	if err := stream.WriteSlot(it); err != nil {
		return err
	}
	stream.WriteByte(p.Slot)
	stream.WriteByte(p.SelectedSlot)
	return nil
}

func (p *MobEquipmentPacket) Decode(stream *BinaryStream) error {
	var err error

	p.EntityID, err = stream.ReadBELong()
	if err != nil {
		if logger.IsDebugPacketEnabled() {
			logger.DebugPacket("MobEquipment: failed to read EntityID", "error", err)
		}
		return err
	}

	p.Item, err = stream.ReadSlot()
	if err != nil {
		if logger.IsDebugPacketEnabled() {
			logger.DebugPacket("MobEquipment: failed to read item", "error", err)
		}
		return err
	}
	if !p.Item.IsAir() {
		p.ItemID = int16(p.Item.ID)
		p.ItemCount = int8(p.Item.Count)
		p.ItemMeta = uint16(p.Item.Meta)
	}

	p.Slot, err = stream.ReadByte()
	if err != nil {
		return err
	}
	p.SelectedSlot, err = stream.ReadByte()
	if err != nil {
		return err
	}

	return nil
}
