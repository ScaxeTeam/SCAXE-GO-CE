package protocol

import (
	"github.com/scaxe/scaxe-go/pkg/item"
	"github.com/google/uuid"
)

const (
	EntryShapeless   int32 = 0
	EntryShaped      int32 = 1
	EntryFurnace     int32 = 2
	EntryFurnaceData int32 = 3
	EntryEnchantList int32 = 4
)

type ShapelessRecipe struct {
	UUID   uuid.UUID
	Inputs []item.Item
	Output item.Item
}

type ShapedRecipe struct {
	UUID   uuid.UUID
	Width  int32
	Height int32
	Inputs []item.Item
	Output item.Item
}

type FurnaceRecipe struct {
	InputID   int32
	InputMeta int32
	Output    item.Item
}

type EnchantmentEntry struct {
	Cost         int32
	Enchantments []EnchantData
	RandomName   string
}

type EnchantData struct {
	ID    int32
	Level int32
}

type EnchantmentList struct {
	Entries []EnchantmentEntry
}

type CraftingEntry struct {
	Type int32
	Data []byte
}

type CraftingDataPacket struct {
	BasePacket
	Entries      []CraftingEntry
	CleanRecipes bool
}

func NewCraftingDataPacket() *CraftingDataPacket {
	return &CraftingDataPacket{
		BasePacket: BasePacket{PacketID: IDCraftingData},
		Entries:    make([]CraftingEntry, 0),
	}
}

func (p *CraftingDataPacket) Name() string {
	return "CraftingDataPacket"
}

func (p *CraftingDataPacket) AddShapelessRecipe(recipe ShapelessRecipe) error {
	stream := NewBinaryStream()

	stream.WriteInt(int32(len(recipe.Inputs)))
	for _, inp := range recipe.Inputs {
		if err := stream.WriteSlot(inp); err != nil {
			return err
		}
	}

	stream.WriteInt(1)
	if err := stream.WriteSlot(recipe.Output); err != nil {
		return err
	}

	stream.WriteUUID(recipe.UUID.String())

	p.Entries = append(p.Entries, CraftingEntry{
		Type: EntryShapeless,
		Data: stream.Bytes(),
	})
	return nil
}

func (p *CraftingDataPacket) AddShapedRecipe(recipe ShapedRecipe) error {
	stream := NewBinaryStream()

	stream.WriteInt(recipe.Width)
	stream.WriteInt(recipe.Height)

	for _, inp := range recipe.Inputs {
		if err := stream.WriteSlot(inp); err != nil {
			return err
		}
	}

	stream.WriteInt(1)
	if err := stream.WriteSlot(recipe.Output); err != nil {
		return err
	}

	stream.WriteUUID(recipe.UUID.String())

	p.Entries = append(p.Entries, CraftingEntry{
		Type: EntryShaped,
		Data: stream.Bytes(),
	})
	return nil
}

func (p *CraftingDataPacket) AddFurnaceRecipe(recipe FurnaceRecipe) error {
	stream := NewBinaryStream()

	entryType := EntryFurnace
	if recipe.InputMeta != -1 {

		stream.WriteInt((recipe.InputID << 16) | recipe.InputMeta)
		entryType = EntryFurnaceData
	} else {
		stream.WriteInt(recipe.InputID)
	}

	if err := stream.WriteSlot(recipe.Output); err != nil {
		return err
	}

	p.Entries = append(p.Entries, CraftingEntry{
		Type: entryType,
		Data: stream.Bytes(),
	})
	return nil
}

func (p *CraftingDataPacket) AddEnchantList(list EnchantmentList) {
	stream := NewBinaryStream()

	stream.WriteByte(byte(len(list.Entries)))
	for _, entry := range list.Entries {
		stream.WriteInt(entry.Cost)
		stream.WriteByte(byte(len(entry.Enchantments)))
		for _, ench := range entry.Enchantments {
			stream.WriteInt(ench.ID)
			stream.WriteInt(ench.Level)
		}
		// Android 0.14 的 PacketUtil::writeString 使用大端 uint16 长度，
		// 不是后续协议常见的 VarInt 字符串。
		stream.WriteString16(entry.RandomName)
	}

	p.Entries = append(p.Entries, CraftingEntry{
		Type: EntryEnchantList,
		Data: stream.Bytes(),
	})
}

func (p *CraftingDataPacket) Encode(stream *BinaryStream) error {
	EncodeHeader(stream, p.ID())

	stream.WriteInt(int32(len(p.Entries)))

	for _, entry := range p.Entries {
		stream.WriteInt(entry.Type)
		stream.WriteInt(int32(len(entry.Data)))
		stream.WriteBytes(entry.Data)
	}

	if p.CleanRecipes {
		stream.WriteByte(1)
	} else {
		stream.WriteByte(0)
	}
	return nil
}

func (p *CraftingDataPacket) Decode(stream *BinaryStream) error {
	return nil
}

func init() {
	RegisterPacket(IDCraftingData, func() DataPacket { return NewCraftingDataPacket() })
}
