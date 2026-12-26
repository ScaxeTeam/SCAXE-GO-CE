package itemwire

import (
	"fmt"

	"github.com/scaxe/scaxe-go/pkg/item"
	"github.com/scaxe/scaxe-go/pkg/nbt"
)

var peToJEEnchantmentID = map[int16]int16{
	0:  0,
	1:  1,
	2:  2,
	3:  3,
	4:  4,
	5:  7,
	6:  5,
	8:  6,
	9:  16,
	10: 17,
	11: 18,
	12: 19,
	13: 20,
	14: 21,
	15: 32,
	16: 33,
	17: 34,
	18: 35,
	19: 48,
	20: 49,
	21: 50,
	22: 51,
	23: 61,
	24: 62,
}

var jeToPEEnchantmentID = func() map[int16]int16 {
	out := make(map[int16]int16, len(peToJEEnchantmentID))
	for peID, jeID := range peToJEEnchantmentID {
		out[jeID] = peID
	}
	return out
}()

func canonicalizeJENBT(itemID int, root *nbt.CompoundTag) (*nbt.CompoundTag, error) {
	out, err := cloneEmptyRoot(root)
	if err != nil {
		return nil, err
	}

	enchantmentKey := "ench"
	if itemID == item.ENCHANTED_BOOK {
		if out.Has("ench") {
			return nil, fmt.Errorf("JE enchanted book contains ambiguous ench tag")
		}
		if out.Has("StoredEnchantments") {
			stored := out.Get("StoredEnchantments")
			out.Remove("StoredEnchantments")
			stored.SetName("ench")
			out.Set(stored)
			enchantmentKey = "ench"
		} else {
			enchantmentKey = ""
		}
	}
	if enchantmentKey != "" {
		if err := remapEnchantments(out.Get(enchantmentKey), jeToPEEnchantmentID, "JE 1.7.10", "Android 0.14.3"); err != nil {
			return nil, err
		}
	}
	if isLeatherArmor(itemID) {
		if out.Has("customColor") {
			return nil, fmt.Errorf("JE leather armor contains ambiguous customColor tag")
		}
		if display := out.GetCompound("display"); display != nil && display.Has("color") {
			color := display.Get("color")
			display.Remove("color")
			color.SetName("customColor")
			out.Set(color)
		}
	}
	return out, nil
}

func prepareJENBT(itemID int, root *nbt.CompoundTag) (*nbt.CompoundTag, error) {
	out, err := cloneEmptyRoot(root)
	if err != nil {
		return nil, err
	}

	if out.Has("ench") {
		if err := remapEnchantments(out.Get("ench"), peToJEEnchantmentID, "Android 0.14.3", "JE 1.7.10"); err != nil {
			return nil, err
		}
	}
	if itemID == item.ENCHANTED_BOOK && out.Has("StoredEnchantments") {
		return nil, fmt.Errorf("Android enchanted book contains ambiguous StoredEnchantments tag")
	}
	if itemID == item.ENCHANTED_BOOK && out.Has("ench") {
		stored := out.Get("ench")
		out.Remove("ench")
		stored.SetName("StoredEnchantments")
		out.Set(stored)
	}
	if isLeatherArmor(itemID) {
		display := out.GetCompound("display")
		if display != nil && display.Has("color") {
			return nil, fmt.Errorf("Android leather armor contains ambiguous display.color tag")
		}
		if !out.Has("customColor") {
			return out, nil
		}
		if display == nil {
			if out.Has("display") {
				return nil, fmt.Errorf("Android leather armor display tag is not a compound")
			}
			display = nbt.NewCompoundTag("display")
			out.Set(display)
		}
		color := out.Get("customColor")
		out.Remove("customColor")
		color.SetName("color")
		display.Set(color)
	}
	return out, nil
}

func remapEnchantments(tag nbt.Tag, mapping map[int16]int16, from, to string) error {
	if tag == nil {
		return nil
	}
	list, ok := tag.(*nbt.ListTag)
	if !ok {
		// 未知自定义 tag 可逐字保留；只有标准 compound list 才具有附魔 ID 语义。
		return nil
	}
	if list.TagType() == nbt.TagEnd && list.Len() == 0 {
		return nil
	}
	if list.TagType() != nbt.TagCompound {
		return nil
	}
	for index := 0; index < list.Len(); index++ {
		entry, ok := list.Get(index).(*nbt.CompoundTag)
		if !ok {
			return fmt.Errorf("%s enchantment %d is not a compound", from, index)
		}
		idTag, ok := entry.Get("id").(*nbt.ShortTag)
		if !ok {
			return fmt.Errorf("%s enchantment %d has no Short id", from, index)
		}
		fromID := idTag.Value().(int16)
		toID, ok := mapping[fromID]
		if !ok {
			return fmt.Errorf("%s enchantment id %d has no %s equivalent", from, fromID, to)
		}
		if err := idTag.SetValue(toID); err != nil {
			return fmt.Errorf("map %s enchantment id %d: %w", from, fromID, err)
		}
	}
	return nil
}

func isLeatherArmor(itemID int) bool {
	return itemID >= item.LEATHER_CAP && itemID <= item.LEATHER_BOOTS
}
