package itemwire

import (
	"bytes"
	"testing"

	"github.com/scaxe/scaxe-go/pkg/item"
	"github.com/scaxe/scaxe-go/pkg/nbt"
)

func benchmarkTaggedItem() item.Item {
	it := item.NewItem(item.DIAMOND_SWORD, 17, 1)
	root := nbt.NewCompoundTag("")
	display := nbt.NewCompoundTag("display")
	display.Set(nbt.NewStringTag("Name", "Android 0.14.3 命名物品 😀"))
	root.Set(display)
	enchantments := nbt.NewListTag("ench", nbt.TagCompound)
	for id := int16(9); id <= 14; id++ {
		entry := nbt.NewCompoundTag("")
		entry.Set(nbt.NewShortTag("id", id))
		entry.Set(nbt.NewShortTag("lvl", 3))
		enchantments.Add(entry)
	}
	root.Set(enchantments)
	it.SetNBT(root)
	return it
}

func BenchmarkWriteJEItemTagged(b *testing.B) {
	it := benchmarkTaggedItem()
	b.ReportAllocs()
	for index := 0; index < b.N; index++ {
		var wire bytes.Buffer
		if err := WriteJEItem(&wire, it); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReadJEItemTagged(b *testing.B) {
	it := benchmarkTaggedItem()
	var encoded bytes.Buffer
	if err := WriteJEItem(&encoded, it); err != nil {
		b.Fatal(err)
	}
	wire := append([]byte(nil), encoded.Bytes()...)
	b.ReportAllocs()
	for index := 0; index < b.N; index++ {
		if _, err := ReadJEItem(bytes.NewReader(wire)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEqualTagged(b *testing.B) {
	left := benchmarkTaggedItem()
	right := left.Clone()
	b.ReportAllocs()
	for index := 0; index < b.N; index++ {
		if !left.EqualsExact(right) {
			b.Fatal("equal tagged items differ")
		}
	}
}
