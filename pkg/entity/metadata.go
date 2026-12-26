package entity

import (
	"fmt"

	"github.com/scaxe/scaxe-go/pkg/item"
	"github.com/scaxe/scaxe-go/pkg/protocol"
)

const (
	DataTypeByte   = 0
	DataTypeShort  = 1
	DataTypeInt    = 2
	DataTypeFloat  = 3
	DataTypeString = 4
	DataTypeSlot   = 5
	DataTypePos    = 6
	DataTypeLong   = 7
)

const (
	DataFlags              = 0
	DataAir                = 1
	DataNameTag            = 2
	DataShowNameTag        = 3
	DataSilent             = 4
	DataPotionColor        = 7
	DataPotionAmbient      = 8
	DataZombieIsBaby       = 12
	DataAgeableFlags       = 14
	DataAnimalFlags        = 14
	DataIsBaby             = 14
	DataNoAI               = 15
	DataProfessionID       = 16
	DataPotionID           = 16
	DataSlimeSize          = 16
	DataColorInfo          = 16
	DataIsResting          = 16
	DataCharge             = 16
	DataPlayerFlags        = 16
	DataHurtTime           = 17
	DataPlayerBedPos       = 17
	DataShooterID          = 17
	DataOwnerEID           = 17
	DataHurtDirection      = 18
	DataRabbitType         = 18
	DataCatType            = 18
	DataHurtDamage         = 19
	DataBlockInfo          = 20
	DataWoodID             = 20
	DataMinecartBlock      = 20
	DataInLove             = 21
	DataMinecartOffset     = 21
	DataMinecartHasDisplay = 22
	DataLeadHolder         = 23
	DataLead               = 24
)

const (
	DataFlagOnFire    = 0
	DataFlagSneaking  = 1
	DataFlagRiding    = 2
	DataFlagSprinting = 3
	DataFlagAction    = 4
	DataFlagInvisible = 5
	DataFlagTempted   = 6
)

const (
	DataAnimalFlagIsBaby     = 0
	DataAnimalFlagSitting    = 1
	DataAnimalFlagAngry      = 2
	DataAnimalFlagInterested = 3
)

const (
	DataPlayerFlagSleep = 1
	DataPlayerFlagDead  = 2
)

type MetadataProperty struct {
	Type  int
	Value interface{}
}

type MetadataStore struct {
	Properties map[int]*MetadataProperty
}

func NewMetadataStore() *MetadataStore {
	m := &MetadataStore{
		Properties: make(map[int]*MetadataProperty),
	}

	m.SetByte(DataFlags, 0)
	m.SetShort(DataAir, 300)
	m.SetString(DataNameTag, "")
	m.SetByte(DataShowNameTag, 1)
	m.SetByte(DataSilent, 0)
	m.SetByte(DataNoAI, 0)
	m.SetLong(DataLeadHolder, -1)
	m.SetByte(DataLead, 0)
	return m
}

func (m *MetadataStore) SetByte(key int, value byte) {
	m.Properties[key] = &MetadataProperty{Type: DataTypeByte, Value: value}
}

func (m *MetadataStore) SetShort(key int, value int16) {
	m.Properties[key] = &MetadataProperty{Type: DataTypeShort, Value: value}
}

func (m *MetadataStore) SetInt(key int, value int32) {
	m.Properties[key] = &MetadataProperty{Type: DataTypeInt, Value: value}
}

func (m *MetadataStore) SetFloat(key int, value float32) {
	m.Properties[key] = &MetadataProperty{Type: DataTypeFloat, Value: value}
}

func (m *MetadataStore) SetString(key int, value string) {
	m.Properties[key] = &MetadataProperty{Type: DataTypeString, Value: value}
}

func (m *MetadataStore) SetLong(key int, value int64) {
	m.Properties[key] = &MetadataProperty{Type: DataTypeLong, Value: value}
}

func (m *MetadataStore) SetSlot(key int, value item.Item) {
	m.Properties[key] = &MetadataProperty{Type: DataTypeSlot, Value: value.Clone()}
}

func (m *MetadataStore) GetByte(key int) byte {
	if prop, ok := m.Properties[key]; ok {
		if v, ok := prop.Value.(byte); ok {
			return v
		}
	}
	return 0
}

func (m *MetadataStore) GetShort(key int) int16 {
	if prop, ok := m.Properties[key]; ok {
		if v, ok := prop.Value.(int16); ok {
			return v
		}
	}
	return 0
}

func (m *MetadataStore) GetInt(key int) int32 {
	if prop, ok := m.Properties[key]; ok {
		if v, ok := prop.Value.(int32); ok {
			return v
		}
	}
	return 0
}

func (m *MetadataStore) GetFloat(key int) float32 {
	if prop, ok := m.Properties[key]; ok {
		if v, ok := prop.Value.(float32); ok {
			return v
		}
	}
	return 0
}

func (m *MetadataStore) GetString(key int) string {
	if prop, ok := m.Properties[key]; ok {
		if v, ok := prop.Value.(string); ok {
			return v
		}
	}
	return ""
}

func (m *MetadataStore) GetLong(key int) int64 {
	if prop, ok := m.Properties[key]; ok {
		if v, ok := prop.Value.(int64); ok {
			return v
		}
	}
	return 0
}

func (m *MetadataStore) GetSlot(key int) item.Item {
	if prop, ok := m.Properties[key]; ok {
		if value, ok := prop.Value.(item.Item); ok {
			return value.Clone()
		}
	}
	return item.Air()
}

func (m *MetadataStore) SetFlag(propertyKey int, flagBit int, value bool) {
	current := m.GetByte(propertyKey)
	if value {
		current |= 1 << flagBit
	} else {
		current &^= 1 << flagBit
	}
	m.SetByte(propertyKey, current)
}

func (m *MetadataStore) GetFlag(propertyKey int, flagBit int) bool {
	current := m.GetByte(propertyKey)
	return (current & (1 << flagBit)) != 0
}

func (m *MetadataStore) Clone() *MetadataStore {
	clone := &MetadataStore{
		Properties: make(map[int]*MetadataProperty),
	}
	for k, v := range m.Properties {
		value := v.Value
		if slot, ok := value.(item.Item); ok {
			value = slot.Clone()
		}
		clone.Properties[k] = &MetadataProperty{
			Type:  v.Type,
			Value: value,
		}
	}
	return clone
}

func (m *MetadataStore) Encode() ([]byte, error) {
	metadata := protocol.NewMetadataMap()
	for index, prop := range m.Properties {
		if index < 0 || index >= 32 {
			continue
		}
		switch prop.Type {
		case DataTypeByte:
			value, ok := prop.Value.(byte)
			if !ok {
				return nil, fmt.Errorf("metadata %d expects byte, got %T", index, prop.Value)
			}
			metadata.PutByte(index, value)
		case DataTypeShort:
			value, ok := prop.Value.(int16)
			if !ok {
				return nil, fmt.Errorf("metadata %d expects int16, got %T", index, prop.Value)
			}
			metadata.PutShort(index, value)
		case DataTypeInt:
			value, ok := prop.Value.(int32)
			if !ok {
				return nil, fmt.Errorf("metadata %d expects int32, got %T", index, prop.Value)
			}
			metadata.PutInt(index, value)
		case DataTypeFloat:
			value, ok := prop.Value.(float32)
			if !ok {
				return nil, fmt.Errorf("metadata %d expects float32, got %T", index, prop.Value)
			}
			metadata.PutFloat(index, value)
		case DataTypeString:
			value, ok := prop.Value.(string)
			if !ok {
				return nil, fmt.Errorf("metadata %d expects string, got %T", index, prop.Value)
			}
			metadata.PutString(index, value)
		case DataTypeSlot:
			value, ok := prop.Value.(item.Item)
			if !ok {
				return nil, fmt.Errorf("metadata %d expects item, got %T", index, prop.Value)
			}
			metadata.PutSlot(index, value)
		case DataTypeLong:
			value, ok := prop.Value.(int64)
			if !ok {
				return nil, fmt.Errorf("metadata %d expects int64, got %T", index, prop.Value)
			}
			metadata.PutLong(index, value)
		default:
			return nil, fmt.Errorf("metadata %d has unsupported type %d", index, prop.Type)
		}
	}
	return protocol.EncodeMetadata(metadata)
}
