package protocol

import (
	"fmt"

	"github.com/scaxe/scaxe-go/pkg/item"
)

type CraftingEventPacket struct {
	BasePacket
	WindowID byte
	Type     int32
	UUID1    int64
	UUID2    int64
	Input    []item.Item
	Output   []item.Item
}

func NewCraftingEventPacket() *CraftingEventPacket {
	return &CraftingEventPacket{
		BasePacket: BasePacket{PacketID: IDCraftingEvent},
		Input:      make([]item.Item, 0),
		Output:     make([]item.Item, 0),
	}
}

func (p *CraftingEventPacket) Name() string {
	return "CraftingEventPacket"
}

func (p *CraftingEventPacket) Encode(stream *BinaryStream) error {

	return nil
}

func (p *CraftingEventPacket) Decode(stream *BinaryStream) error {
	var err error

	p.WindowID, err = stream.ReadByte()
	if err != nil {
		return err
	}

	p.Type, err = stream.ReadInt()
	if err != nil {
		return err
	}

	p.UUID1, err = stream.ReadLong()
	if err != nil {
		return err
	}
	p.UUID2, err = stream.ReadLong()
	if err != nil {
		return err
	}

	inputCount, err := stream.ReadInt()
	if err != nil {
		return err
	}
	if err := validateCraftingEventItemCount(
		"input",
		inputCount,
		stream.Len(),
	); err != nil {
		return err
	}
	p.Input = make([]item.Item, int(inputCount))
	for i := int32(0); i < inputCount; i++ {
		p.Input[i], err = readSlot(stream)
		if err != nil {
			return err
		}
	}

	outputCount, err := stream.ReadInt()
	if err != nil {
		return err
	}
	if err := validateCraftingEventItemCount(
		"output",
		outputCount,
		stream.Len(),
	); err != nil {
		return err
	}
	p.Output = make([]item.Item, int(outputCount))
	for i := int32(0); i < outputCount; i++ {
		p.Output[i], err = readSlot(stream)
		if err != nil {
			return err
		}
	}

	return nil
}

func validateCraftingEventItemCount(
	field string,
	count int32,
	remaining int,
) error {
	// Android 0.14 的 air 槽也至少占一个 big-endian int16。用剩余包体
	// 推导上限，可同时拒绝负数与不可能的分配，而无需猜测配方数量阈值。
	if count < 0 || int64(count) > int64(remaining/2) {
		return fmt.Errorf(
			"invalid crafting event %s count %d for %d remaining bytes",
			field,
			count,
			remaining,
		)
	}
	return nil
}

func init() {
	RegisterPacket(IDCraftingEvent, func() DataPacket { return NewCraftingEventPacket() })
}
