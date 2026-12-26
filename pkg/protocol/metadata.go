package protocol

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"

	"github.com/scaxe/scaxe-go/pkg/item"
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
	DataFlags         = 0
	DataAir           = 1
	DataNametag       = 2
	DataShowNametag   = 3
	DataSilent        = 4
	DataZombieIsBaby  = 12
	DataAgeableFlags  = 14
	DataAnimalFlags   = 14
	DataIsBaby        = 14
	DataNoAI          = 15
	DataSlimeSize     = 16
	DataLeadHolder    = 23
	DataLeadHolderEID = 23
	DataLead          = 24
)

const (
	DataFlagOnFire    = 0
	DataFlagSneaking  = 1
	DataFlagRiding    = 2
	DataFlagSprinting = 3
	DataFlagAction    = 4
	DataFlagInvisible = 5
)

const (
	DataAnimalFlagIsBaby = 0
)

type MetadataMap map[int]interface{}

func NewMetadataMap() MetadataMap {
	return make(MetadataMap)
}

func (m MetadataMap) PutByte(key int, value byte) {
	m[key] = value
}

func (m MetadataMap) PutShort(key int, value int16) {
	m[key] = value
}

func (m MetadataMap) PutInt(key int, value int32) {
	m[key] = value
}

func (m MetadataMap) PutFloat(key int, value float32) {
	m[key] = value
}

func (m MetadataMap) PutString(key int, value string) {
	m[key] = value
}

func (m MetadataMap) PutLong(key int, value int64) {
	m[key] = value
}

func (m MetadataMap) PutSlot(key int, value item.Item) {
	m[key] = value
}

func EncodeMetadata(m MetadataMap) ([]byte, error) {
	var buf []byte

	keys := make([]int, 0, len(m))
	for key := range m {
		if key < 32 {
			keys = append(keys, key)
		}
	}
	sort.Ints(keys)

	for _, key := range keys {
		value := m[key]

		var typeID byte
		switch value.(type) {
		case byte:
			typeID = DataTypeByte
		case int16:
			typeID = DataTypeShort
		case int32:
			typeID = DataTypeInt
		case float32:
			typeID = DataTypeFloat
		case string:
			typeID = DataTypeString
		case int64:
			typeID = DataTypeLong
		case item.Item:
			typeID = DataTypeSlot

		default:
			continue
		}

		header := (typeID << 5) | byte(key&0x1F)
		buf = append(buf, header)

		switch v := value.(type) {
		case byte:
			buf = append(buf, v)
		case int16:
			b := make([]byte, 2)
			binary.LittleEndian.PutUint16(b, uint16(v))
			buf = append(buf, b...)
		case int32:
			b := make([]byte, 4)
			binary.LittleEndian.PutUint32(b, uint32(v))
			buf = append(buf, b...)
		case float32:
			b := make([]byte, 4)
			binary.LittleEndian.PutUint32(b, math.Float32bits(v))
			buf = append(buf, b...)
		case string:
			strBytes := []byte(v)
			lenBytes := make([]byte, 2)
			binary.LittleEndian.PutUint16(lenBytes, uint16(len(strBytes)))
			buf = append(buf, lenBytes...)
			buf = append(buf, strBytes...)
		case int64:
			b := make([]byte, 8)
			binary.LittleEndian.PutUint64(b, uint64(v))
			buf = append(buf, b...)
		case item.Item:
			stream := NewBinaryStream()
			if err := stream.WriteSlot(v); err != nil {
				return nil, fmt.Errorf("encode metadata slot %d: %w", key, err)
			}
			buf = append(buf, stream.Bytes()...)
		}
	}

	buf = append(buf, 0x7f)

	return buf, nil
}
