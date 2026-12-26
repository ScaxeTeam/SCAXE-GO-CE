package nbt

import (
	"bytes"
)

// Equal 比较 NBT 的语义值。Compound 键顺序、根名和 list 元素名不属于值，
// 因而不会让同一物品因为两端序列化顺序不同而被误判成不同物品。
func Equal(a, b Tag) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if a.Type() != b.Type() {
		return false
	}

	switch left := a.(type) {
	case *EndTag:
		_, ok := b.(*EndTag)
		return ok
	case *ByteTag:
		right, ok := b.(*ByteTag)
		return ok && left.value == right.value
	case *ShortTag:
		right, ok := b.(*ShortTag)
		return ok && left.value == right.value
	case *IntTag:
		right, ok := b.(*IntTag)
		return ok && left.value == right.value
	case *LongTag:
		right, ok := b.(*LongTag)
		return ok && left.value == right.value
	case *FloatTag:
		right, ok := b.(*FloatTag)
		return ok && left.value == right.value
	case *DoubleTag:
		right, ok := b.(*DoubleTag)
		return ok && left.value == right.value
	case *ByteArrayTag:
		right, ok := b.(*ByteArrayTag)
		return ok && bytes.Equal(left.value, right.value)
	case *StringTag:
		right, ok := b.(*StringTag)
		return ok && left.value == right.value
	case *ListTag:
		right, ok := b.(*ListTag)
		if !ok || left.tagType != right.tagType || len(left.value) != len(right.value) {
			return false
		}
		for index := range left.value {
			if !Equal(left.value[index], right.value[index]) {
				return false
			}
		}
		return true
	case *CompoundTag:
		right, ok := b.(*CompoundTag)
		if !ok || len(left.value) != len(right.value) {
			return false
		}
		for key, leftTag := range left.value {
			rightTag, exists := right.value[key]
			if !exists || !Equal(leftTag, rightTag) {
				return false
			}
		}
		return true
	case *IntArrayTag:
		right, ok := b.(*IntArrayTag)
		if !ok || len(left.value) != len(right.value) {
			return false
		}
		for index := range left.value {
			if left.value[index] != right.value[index] {
				return false
			}
		}
		return true
	default:
		return false
	}
}
