package nbt

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"unicode/utf8"
)

// StringEncoding 描述 NBT 字符串在长度字段之后采用的字符编码。
// Android 0.14 使用原始 UTF-8，JE 1.7.10 的 DataInput/DataOutput 使用 Modified UTF-8。
type StringEncoding uint8

const (
	StringUTF8 StringEncoding = iota
	StringModifiedUTF8
)

// CodecOptions 为不可信 NBT 输入提供显式边界。调用方必须给出全部正数限制，
// 避免通用 NBT 层暗自猜测某个协议版本的安全阈值。
type CodecOptions struct {
	Endian         Endianness
	StringEncoding StringEncoding
	MaxBytes       int
	MaxDepth       int
	MaxTags        int
	MaxStringBytes int
}

func (o CodecOptions) validate() error {
	if o.Endian != LittleEndian && o.Endian != BigEndian {
		return fmt.Errorf("invalid NBT endianness: %d", o.Endian)
	}
	if o.StringEncoding != StringUTF8 && o.StringEncoding != StringModifiedUTF8 {
		return fmt.Errorf("invalid NBT string encoding: %d", o.StringEncoding)
	}
	if o.MaxBytes <= 0 {
		return fmt.Errorf("invalid NBT byte limit: %d", o.MaxBytes)
	}
	if o.MaxDepth < 0 {
		return fmt.Errorf("invalid NBT depth limit: %d", o.MaxDepth)
	}
	if o.MaxTags <= 0 {
		return fmt.Errorf("invalid NBT tag limit: %d", o.MaxTags)
	}
	if o.MaxStringBytes <= 0 || o.MaxStringBytes > math.MaxUint16 {
		return fmt.Errorf("invalid NBT string byte limit: %d", o.MaxStringBytes)
	}
	return nil
}

// DecodeCompound 解码一棵完整的命名 Compound 根，并拒绝尾随字节。
func DecodeCompound(data []byte, options CodecOptions) (*CompoundTag, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	if len(data) > options.MaxBytes {
		return nil, fmt.Errorf("NBT payload is too large: %d > %d bytes", len(data), options.MaxBytes)
	}

	d := codecDecoder{
		data:      data,
		options:   options,
		byteOrder: codecByteOrder(options.Endian),
	}
	tag, err := d.readNamedTag(0)
	if err != nil {
		return nil, err
	}
	root, ok := tag.(*CompoundTag)
	if !ok {
		return nil, fmt.Errorf("NBT root must be CompoundTag, got %T", tag)
	}
	if d.offset != len(data) {
		return nil, fmt.Errorf("NBT payload has %d trailing bytes", len(data)-d.offset)
	}
	return root, nil
}

// EncodeCompound 以确定性的 compound 键顺序编码完整根标签。
func EncodeCompound(root *CompoundTag, options CodecOptions) ([]byte, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("NBT root is nil")
	}

	w := codecEncoder{
		options:   options,
		byteOrder: codecByteOrder(options.Endian),
	}
	if err := w.writeNamedTag(root, root.Name(), 0); err != nil {
		return nil, err
	}
	return append([]byte(nil), w.buf.Bytes()...), nil
}

func codecByteOrder(endian Endianness) binary.ByteOrder {
	if endian == BigEndian {
		return binary.BigEndian
	}
	return binary.LittleEndian
}

type codecDecoder struct {
	data      []byte
	offset    int
	tagCount  int
	options   CodecOptions
	byteOrder binary.ByteOrder
}

func (d *codecDecoder) read(n int) ([]byte, error) {
	if n < 0 {
		return nil, fmt.Errorf("negative NBT read length: %d", n)
	}
	if n > len(d.data)-d.offset {
		return nil, fmt.Errorf("truncated NBT payload: need %d bytes, have %d", n, len(d.data)-d.offset)
	}
	out := d.data[d.offset : d.offset+n]
	d.offset += n
	return out, nil
}

func (d *codecDecoder) readByte() (byte, error) {
	data, err := d.read(1)
	if err != nil {
		return 0, err
	}
	return data[0], nil
}

func (d *codecDecoder) readInt16() (int16, error) {
	data, err := d.read(2)
	if err != nil {
		return 0, err
	}
	return int16(d.byteOrder.Uint16(data)), nil
}

func (d *codecDecoder) readUint16() (uint16, error) {
	data, err := d.read(2)
	if err != nil {
		return 0, err
	}
	return d.byteOrder.Uint16(data), nil
}

func (d *codecDecoder) readInt32() (int32, error) {
	data, err := d.read(4)
	if err != nil {
		return 0, err
	}
	return int32(d.byteOrder.Uint32(data)), nil
}

func (d *codecDecoder) readInt64() (int64, error) {
	data, err := d.read(8)
	if err != nil {
		return 0, err
	}
	return int64(d.byteOrder.Uint64(data)), nil
}

func (d *codecDecoder) readFloat32() (float32, error) {
	data, err := d.read(4)
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(d.byteOrder.Uint32(data)), nil
}

func (d *codecDecoder) readFloat64() (float64, error) {
	data, err := d.read(8)
	if err != nil {
		return 0, err
	}
	return math.Float64frombits(d.byteOrder.Uint64(data)), nil
}

func (d *codecDecoder) readString() (string, error) {
	length, err := d.readUint16()
	if err != nil {
		return "", err
	}
	if int(length) > d.options.MaxStringBytes {
		return "", fmt.Errorf("NBT string is too large: %d > %d bytes", length, d.options.MaxStringBytes)
	}
	data, err := d.read(int(length))
	if err != nil {
		return "", err
	}
	switch d.options.StringEncoding {
	case StringUTF8:
		if !utf8.Valid(data) {
			return "", fmt.Errorf("NBT string is not valid UTF-8")
		}
		return string(data), nil
	case StringModifiedUTF8:
		return decodeModifiedUTF8(data)
	default:
		return "", fmt.Errorf("unsupported NBT string encoding: %d", d.options.StringEncoding)
	}
}

func (d *codecDecoder) countTag() error {
	if d.tagCount >= d.options.MaxTags {
		return fmt.Errorf("NBT tag count exceeds limit: %d", d.options.MaxTags)
	}
	d.tagCount++
	return nil
}

func (d *codecDecoder) readNamedTag(depth int) (Tag, error) {
	tagType, err := d.readByte()
	if err != nil {
		return nil, err
	}
	if tagType == TagEnd {
		return NewEndTag(), nil
	}
	if CreateTag(tagType) == nil {
		return nil, fmt.Errorf("unknown NBT tag type: %d", tagType)
	}
	name, err := d.readString()
	if err != nil {
		return nil, fmt.Errorf("read NBT tag name: %w", err)
	}
	tag, err := d.readPayload(tagType, depth)
	if err != nil {
		return nil, fmt.Errorf("read NBT tag %q type %d: %w", name, tagType, err)
	}
	tag.SetName(name)
	return tag, nil
}

func (d *codecDecoder) readPayload(tagType byte, depth int) (Tag, error) {
	if (tagType == TagList || tagType == TagCompound) && depth > d.options.MaxDepth {
		return nil, fmt.Errorf("NBT container depth exceeds limit: %d > %d", depth, d.options.MaxDepth)
	}
	if err := d.countTag(); err != nil {
		return nil, err
	}

	switch tagType {
	case TagByte:
		value, err := d.readByte()
		if err != nil {
			return nil, err
		}
		return NewByteTag("", int8(value)), nil
	case TagShort:
		value, err := d.readInt16()
		if err != nil {
			return nil, err
		}
		return NewShortTag("", value), nil
	case TagInt:
		value, err := d.readInt32()
		if err != nil {
			return nil, err
		}
		return NewIntTag("", value), nil
	case TagLong:
		value, err := d.readInt64()
		if err != nil {
			return nil, err
		}
		return NewLongTag("", value), nil
	case TagFloat:
		value, err := d.readFloat32()
		if err != nil {
			return nil, err
		}
		return NewFloatTag("", value), nil
	case TagDouble:
		value, err := d.readFloat64()
		if err != nil {
			return nil, err
		}
		return NewDoubleTag("", value), nil
	case TagByteArray:
		length, err := d.readCollectionLength("byte array", 1)
		if err != nil {
			return nil, err
		}
		value, err := d.read(length)
		if err != nil {
			return nil, err
		}
		return NewByteArrayTag("", append([]byte(nil), value...)), nil
	case TagString:
		value, err := d.readString()
		if err != nil {
			return nil, err
		}
		return NewStringTag("", value), nil
	case TagList:
		elementType, err := d.readByte()
		if err != nil {
			return nil, err
		}
		if CreateTag(elementType) == nil {
			return nil, fmt.Errorf("unknown NBT list element type: %d", elementType)
		}
		lengthValue, err := d.readInt32()
		if err != nil {
			return nil, err
		}
		if lengthValue < 0 {
			return nil, fmt.Errorf("negative NBT list length: %d", lengthValue)
		}
		length := int(lengthValue)
		if elementType == TagEnd && length != 0 {
			return nil, fmt.Errorf("NBT list with End elements must be empty")
		}
		if length > d.options.MaxTags-d.tagCount {
			return nil, fmt.Errorf("NBT list length exceeds remaining tag limit: %d", length)
		}
		list := NewListTag("", elementType)
		list.value = make([]Tag, 0, length)
		for index := 0; index < length; index++ {
			tag, err := d.readPayload(elementType, depth+1)
			if err != nil {
				return nil, fmt.Errorf("read NBT list element %d: %w", index, err)
			}
			tag.SetName("")
			list.value = append(list.value, tag)
		}
		return list, nil
	case TagCompound:
		compound := NewCompoundTag("")
		for {
			tag, err := d.readNamedTag(depth + 1)
			if err != nil {
				return nil, err
			}
			if tag.Type() == TagEnd {
				return compound, nil
			}
			if compound.Has(tag.Name()) {
				return nil, fmt.Errorf("duplicate NBT compound key: %q", tag.Name())
			}
			compound.Set(tag)
		}
	case TagIntArray:
		length, err := d.readCollectionLength("int array", 4)
		if err != nil {
			return nil, err
		}
		value := make([]int32, length)
		for index := range value {
			value[index], err = d.readInt32()
			if err != nil {
				return nil, err
			}
		}
		return NewIntArrayTag("", value), nil
	default:
		return nil, fmt.Errorf("unsupported NBT tag type: %d", tagType)
	}
}

func (d *codecDecoder) readCollectionLength(kind string, elementBytes int) (int, error) {
	lengthValue, err := d.readInt32()
	if err != nil {
		return 0, err
	}
	if lengthValue < 0 {
		return 0, fmt.Errorf("negative NBT %s length: %d", kind, lengthValue)
	}
	length := int64(lengthValue)
	required := length * int64(elementBytes)
	if required > int64(len(d.data)-d.offset) {
		return 0, fmt.Errorf("NBT %s length %d exceeds remaining payload", kind, length)
	}
	if required > int64(d.options.MaxBytes) {
		return 0, fmt.Errorf("NBT %s allocation exceeds byte limit: %d", kind, required)
	}
	return int(length), nil
}

type codecEncoder struct {
	buf       bytes.Buffer
	tagCount  int
	options   CodecOptions
	byteOrder binary.ByteOrder
}

func (w *codecEncoder) write(data []byte) error {
	if len(data) > w.options.MaxBytes-w.buf.Len() {
		return fmt.Errorf("encoded NBT exceeds byte limit: %d", w.options.MaxBytes)
	}
	_, err := w.buf.Write(data)
	return err
}

func (w *codecEncoder) writeByte(value byte) error {
	return w.write([]byte{value})
}

func (w *codecEncoder) writeInt16(value int16) error {
	var data [2]byte
	w.byteOrder.PutUint16(data[:], uint16(value))
	return w.write(data[:])
}

func (w *codecEncoder) writeUint16(value uint16) error {
	var data [2]byte
	w.byteOrder.PutUint16(data[:], value)
	return w.write(data[:])
}

func (w *codecEncoder) writeInt32(value int32) error {
	var data [4]byte
	w.byteOrder.PutUint32(data[:], uint32(value))
	return w.write(data[:])
}

func (w *codecEncoder) writeInt64(value int64) error {
	var data [8]byte
	w.byteOrder.PutUint64(data[:], uint64(value))
	return w.write(data[:])
}

func (w *codecEncoder) writeFloat32(value float32) error {
	var data [4]byte
	w.byteOrder.PutUint32(data[:], math.Float32bits(value))
	return w.write(data[:])
}

func (w *codecEncoder) writeFloat64(value float64) error {
	var data [8]byte
	w.byteOrder.PutUint64(data[:], math.Float64bits(value))
	return w.write(data[:])
}

func (w *codecEncoder) writeString(value string) error {
	var (
		data []byte
		err  error
	)
	switch w.options.StringEncoding {
	case StringUTF8:
		if !utf8.ValidString(value) {
			return fmt.Errorf("NBT string is not valid UTF-8")
		}
		data = []byte(value)
	case StringModifiedUTF8:
		data, err = encodeModifiedUTF8(value)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported NBT string encoding: %d", w.options.StringEncoding)
	}
	if len(data) > w.options.MaxStringBytes {
		return fmt.Errorf("NBT string is too large: %d > %d bytes", len(data), w.options.MaxStringBytes)
	}
	if len(data) > math.MaxUint16 {
		return fmt.Errorf("NBT string exceeds uint16 length: %d", len(data))
	}
	if err := w.writeUint16(uint16(len(data))); err != nil {
		return err
	}
	return w.write(data)
}

func (w *codecEncoder) countTag() error {
	if w.tagCount >= w.options.MaxTags {
		return fmt.Errorf("NBT tag count exceeds limit: %d", w.options.MaxTags)
	}
	w.tagCount++
	return nil
}

func (w *codecEncoder) writeNamedTag(tag Tag, name string, depth int) error {
	if tag == nil {
		return fmt.Errorf("nil NBT tag")
	}
	if tag.Type() == TagEnd {
		return w.writeByte(TagEnd)
	}
	if CreateTag(tag.Type()) == nil {
		return fmt.Errorf("unknown NBT tag type: %d", tag.Type())
	}
	if err := w.writeByte(tag.Type()); err != nil {
		return err
	}
	if err := w.writeString(name); err != nil {
		return err
	}
	return w.writePayload(tag, depth)
}

func (w *codecEncoder) writePayload(tag Tag, depth int) error {
	if (tag.Type() == TagList || tag.Type() == TagCompound) && depth > w.options.MaxDepth {
		return fmt.Errorf("NBT container depth exceeds limit: %d > %d", depth, w.options.MaxDepth)
	}
	if err := w.countTag(); err != nil {
		return err
	}

	switch value := tag.(type) {
	case *ByteTag:
		return w.writeByte(byte(value.value))
	case *ShortTag:
		return w.writeInt16(value.value)
	case *IntTag:
		return w.writeInt32(value.value)
	case *LongTag:
		return w.writeInt64(value.value)
	case *FloatTag:
		return w.writeFloat32(value.value)
	case *DoubleTag:
		return w.writeFloat64(value.value)
	case *ByteArrayTag:
		if len(value.value) > math.MaxInt32 {
			return fmt.Errorf("NBT byte array is too large: %d", len(value.value))
		}
		if err := w.writeInt32(int32(len(value.value))); err != nil {
			return err
		}
		return w.write(value.value)
	case *StringTag:
		return w.writeString(value.value)
	case *ListTag:
		if CreateTag(value.tagType) == nil {
			return fmt.Errorf("unknown NBT list element type: %d", value.tagType)
		}
		if value.tagType == TagEnd && len(value.value) != 0 {
			return fmt.Errorf("NBT list with End elements must be empty")
		}
		if len(value.value) > math.MaxInt32 {
			return fmt.Errorf("NBT list is too large: %d", len(value.value))
		}
		if len(value.value) > w.options.MaxTags-w.tagCount {
			return fmt.Errorf("NBT list length exceeds remaining tag limit: %d", len(value.value))
		}
		if err := w.writeByte(value.tagType); err != nil {
			return err
		}
		if err := w.writeInt32(int32(len(value.value))); err != nil {
			return err
		}
		for index, child := range value.value {
			if child == nil {
				return fmt.Errorf("nil NBT list element at %d", index)
			}
			if child.Type() != value.tagType {
				return fmt.Errorf("NBT list element %d has type %d, want %d", index, child.Type(), value.tagType)
			}
			if err := w.writePayload(child, depth+1); err != nil {
				return fmt.Errorf("write NBT list element %d: %w", index, err)
			}
		}
		return nil
	case *CompoundTag:
		keys := make([]string, 0, len(value.value))
		for key := range value.value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			child := value.value[key]
			if child == nil {
				return fmt.Errorf("nil NBT compound tag for key %q", key)
			}
			if child.Type() == TagEnd {
				return fmt.Errorf("NBT compound key %q contains EndTag", key)
			}
			if err := w.writeNamedTag(child, key, depth+1); err != nil {
				return fmt.Errorf("write NBT compound key %q: %w", key, err)
			}
		}
		return w.writeByte(TagEnd)
	case *IntArrayTag:
		if len(value.value) > math.MaxInt32 {
			return fmt.Errorf("NBT int array is too large: %d", len(value.value))
		}
		if err := w.writeInt32(int32(len(value.value))); err != nil {
			return err
		}
		for _, element := range value.value {
			if err := w.writeInt32(element); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("NBT tag implementation %T does not match type %d", tag, tag.Type())
	}
}
