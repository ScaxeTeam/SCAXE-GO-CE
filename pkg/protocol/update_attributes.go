package protocol

import (
	"github.com/scaxe/scaxe-go/pkg/entity/attribute"
)

type UpdateAttributesPacket struct {
	BasePacket
	EntityID int64
	Entries  []*attribute.Attribute
}

func NewUpdateAttributesPacket() *UpdateAttributesPacket {
	return &UpdateAttributesPacket{
		BasePacket: BasePacket{PacketID: IDUpdateAttributes},
		Entries:    make([]*attribute.Attribute, 0),
	}
}

// NewPlayerExperienceUpdatePacket 构造 Android 0.14 用于本地玩家经验显示的
// 两个属性。集中在协议层可保证 S1F 直译和附魔后的费用校正使用完全相同的
// 名称、范围与 entity ID，避免两个翻译器逐渐产生不同线格式。
func NewPlayerExperienceUpdatePacket(progress float32, level int16) *UpdateAttributesPacket {
	levelAttribute := attribute.NewAttribute(attribute.ExperienceLevel, 0, 2147483647, 0)
	levelAttribute.SetValue(float32(level))
	progressAttribute := attribute.NewAttribute(attribute.Experience, 0, 1, 0)
	progressAttribute.SetValue(progress)

	update := NewUpdateAttributesPacket()
	update.EntityID = 0
	update.Entries = append(update.Entries, levelAttribute, progressAttribute)
	return update
}

func (p *UpdateAttributesPacket) ID() byte {
	return IDUpdateAttributes
}

func (p *UpdateAttributesPacket) Name() string {
	return "UpdateAttributesPacket"
}

func (p *UpdateAttributesPacket) Encode(stream *BinaryStream) error {
	EncodeHeader(stream, p.ID())
	stream.WriteEntityID(p.EntityID)
	stream.WriteShort(int16(len(p.Entries)))

	for _, entry := range p.Entries {
		stream.WriteFloat(entry.MinValue)
		stream.WriteFloat(entry.MaxValue)
		stream.WriteFloat(entry.CurrentValue)

		stream.WriteString16(entry.Name)
	}
	return nil
}

func (p *UpdateAttributesPacket) Decode(stream *BinaryStream) error {
	var err error
	p.EntityID, err = stream.ReadEntityID()
	if err != nil {
		return err
	}

	count, err := stream.ReadShort()
	if err != nil {
		return err
	}

	p.Entries = make([]*attribute.Attribute, count)
	for i := 0; i < int(count); i++ {
		min, _ := stream.ReadFloat()
		max, _ := stream.ReadFloat()
		val, _ := stream.ReadFloat()
		name, _ := stream.ReadString16()
		p.Entries[i] = attribute.NewAttribute(name, min, max, val)
	}
	return nil
}

func init() {
	RegisterPacket(IDUpdateAttributes, func() DataPacket {
		return NewUpdateAttributesPacket()
	})
}
