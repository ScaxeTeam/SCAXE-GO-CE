package itemwire

import (
	"fmt"
	"testing"

	"github.com/scaxe/scaxe-go/pkg/item"
	"github.com/scaxe/scaxe-go/pkg/nbt"
)

func TestEnchantmentIDMappingIsCompleteAndBidirectional(t *testing.T) {
	expected := map[int16]int16{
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
	if len(peToJEEnchantmentID) != len(expected) {
		t.Fatalf("PE->JE mapping length = %d, want %d", len(peToJEEnchantmentID), len(expected))
	}
	if len(jeToPEEnchantmentID) != len(expected) {
		t.Fatalf("JE->PE mapping length = %d, want %d", len(jeToPEEnchantmentID), len(expected))
	}

	for peID, jeID := range expected {
		t.Run(fmt.Sprintf("PE_%d_JE_%d", peID, jeID), func(t *testing.T) {
			if got, ok := peToJEEnchantmentID[peID]; !ok || got != jeID {
				t.Fatalf("PE enchantment %d maps to (%d, %v), want %d", peID, got, ok, jeID)
			}
			if got, ok := jeToPEEnchantmentID[jeID]; !ok || got != peID {
				t.Fatalf("JE enchantment %d maps to (%d, %v), want %d", jeID, got, ok, peID)
			}

			peRoot := itemwireEnchantmentRoot("ench", peID)
			original := peRoot.Clone().(*nbt.CompoundTag)
			jeRoot, err := prepareJENBT(item.DIAMOND_SWORD, peRoot)
			if err != nil {
				t.Fatalf("prepareJENBT(PE %d) error = %v", peID, err)
			}
			if got := itemwireEnchantmentIDs(t, jeRoot, "ench"); len(got) != 1 || got[0] != jeID {
				t.Fatalf("prepared enchantment IDs = %v, want [%d]", got, jeID)
			}
			if got := itemwireEnchantmentLevels(t, jeRoot, "ench"); len(got) != 1 || got[0] != 3 {
				t.Fatalf("prepared enchantment levels = %v, want [3]", got)
			}
			requireItemwireNBTEqual(t, peRoot, original)

			roundTrip, err := canonicalizeJENBT(item.DIAMOND_SWORD, jeRoot)
			if err != nil {
				t.Fatalf("canonicalizeJENBT(JE %d) error = %v", jeID, err)
			}
			requireItemwireNBTEqual(t, roundTrip, peRoot)
		})
	}
}

func TestPrepareJENBTRejectsPE7DepthStrider(t *testing.T) {
	root := itemwireEnchantmentRoot("ench", 7)
	_, err := prepareJENBT(item.DIAMOND_SWORD, root)
	requireItemwireError(t, err, "Android 0.14.3 enchantment id 7 has no JE 1.7.10 equivalent")
}

func TestEnchantedBookRenamesEnchantmentKeyBothWays(t *testing.T) {
	peRoot := itemwireEnchantmentRoot("ench", 23)
	peRoot.Set(nbt.NewStringTag("custom", "preserved"))
	original := peRoot.Clone().(*nbt.CompoundTag)

	jeRoot, err := prepareJENBT(item.ENCHANTED_BOOK, peRoot)
	if err != nil {
		t.Fatalf("prepareJENBT(enchanted book) error = %v", err)
	}
	if jeRoot.Has("ench") {
		t.Fatal("prepared JE enchanted book retained PE ench key")
	}
	if got := itemwireEnchantmentIDs(t, jeRoot, "StoredEnchantments"); len(got) != 1 || got[0] != 61 {
		t.Fatalf("JE StoredEnchantments IDs = %v, want [61]", got)
	}
	if jeRoot.GetString("custom") != "preserved" {
		t.Fatal("prepared JE enchanted book lost unrelated custom tag")
	}
	requireItemwireNBTEqual(t, peRoot, original)

	roundTrip, err := canonicalizeJENBT(item.ENCHANTED_BOOK, jeRoot)
	if err != nil {
		t.Fatalf("canonicalizeJENBT(enchanted book) error = %v", err)
	}
	if roundTrip.Has("StoredEnchantments") {
		t.Fatal("canonicalized PE enchanted book retained JE StoredEnchantments key")
	}
	requireItemwireNBTEqual(t, roundTrip, peRoot)
}

func TestEnchantedBookRejectsConflictingKeys(t *testing.T) {
	peConflict := itemwireEnchantmentRoot("ench", 9)
	peConflict.Set(itemwireEnchantmentList("StoredEnchantments", 16))
	_, err := prepareJENBT(item.ENCHANTED_BOOK, peConflict)
	requireItemwireError(t, err, "StoredEnchantments tag")

	jeConflict := itemwireEnchantmentRoot("ench", 9)
	jeConflict.Set(itemwireEnchantmentList("StoredEnchantments", 16))
	_, err = canonicalizeJENBT(item.ENCHANTED_BOOK, jeConflict)
	requireItemwireError(t, err, "ambiguous ench")

	wrongJEKey := itemwireEnchantmentRoot("ench", 9)
	_, err = canonicalizeJENBT(item.ENCHANTED_BOOK, wrongJEKey)
	requireItemwireError(t, err, "ambiguous ench")
}

func TestLeatherArmorColorMovesBetweenPEAndJE(t *testing.T) {
	peRoot := nbt.NewCompoundTag("")
	peRoot.Set(nbt.NewIntTag("customColor", 0x123456))
	peRoot.Set(nbt.NewStringTag("custom", "preserved"))
	display := nbt.NewCompoundTag("display")
	display.Set(nbt.NewStringTag("Name", "彩色甲"))
	peRoot.Set(display)
	original := peRoot.Clone().(*nbt.CompoundTag)

	jeRoot, err := prepareJENBT(item.LEATHER_CAP, peRoot)
	if err != nil {
		t.Fatalf("prepareJENBT(leather armor) error = %v", err)
	}
	if jeRoot.Has("customColor") {
		t.Fatal("prepared JE leather armor retained PE customColor")
	}
	jeDisplay := jeRoot.GetCompound("display")
	if jeDisplay == nil {
		t.Fatal("prepared JE leather armor has no display compound")
	}
	if got := jeDisplay.GetInt("color"); got != 0x123456 {
		t.Fatalf("prepared JE display.color = %#x, want %#x", got, int32(0x123456))
	}
	if jeDisplay.GetString("Name") != "彩色甲" || jeRoot.GetString("custom") != "preserved" {
		t.Fatal("prepared JE leather armor lost unrelated display/root tags")
	}
	requireItemwireNBTEqual(t, peRoot, original)

	roundTrip, err := canonicalizeJENBT(item.LEATHER_CAP, jeRoot)
	if err != nil {
		t.Fatalf("canonicalizeJENBT(leather armor) error = %v", err)
	}
	requireItemwireNBTEqual(t, roundTrip, peRoot)
}

func TestLeatherArmorRejectsColorConflicts(t *testing.T) {
	peConflict := nbt.NewCompoundTag("")
	peConflict.Set(nbt.NewIntTag("customColor", 0x112233))
	peDisplay := nbt.NewCompoundTag("display")
	peDisplay.Set(nbt.NewIntTag("color", 0x445566))
	peConflict.Set(peDisplay)
	_, err := prepareJENBT(item.LEATHER_CAP, peConflict)
	requireItemwireError(t, err, "display.color tag")

	jeConflict := nbt.NewCompoundTag("")
	jeConflict.Set(nbt.NewIntTag("customColor", 0x112233))
	jeDisplay := nbt.NewCompoundTag("display")
	jeDisplay.Set(nbt.NewIntTag("color", 0x445566))
	jeConflict.Set(jeDisplay)
	_, err = canonicalizeJENBT(item.LEATHER_CAP, jeConflict)
	requireItemwireError(t, err, "ambiguous customColor")

	nonCompoundDisplay := nbt.NewCompoundTag("")
	nonCompoundDisplay.Set(nbt.NewIntTag("customColor", 0x112233))
	nonCompoundDisplay.Set(nbt.NewStringTag("display", "not a compound"))
	_, err = prepareJENBT(item.LEATHER_CAP, nonCompoundDisplay)
	requireItemwireError(t, err, "display tag is not a compound")
}

func TestUnknownCustomTagsSurviveSemanticConversion(t *testing.T) {
	root := nbt.NewCompoundTag("")
	root.Set(nbt.NewStringTag("ench", "custom non-list payload"))
	root.Set(nbt.NewIntTag("customColor", 0xabcdef))
	root.Set(nbt.NewStringTag("StoredEnchantments", "custom non-list payload"))
	root.Set(nbt.NewByteArrayTag("pluginBlob", []byte{0, 1, 2, 3, 255}))
	nested := nbt.NewCompoundTag("plugin")
	nested.Set(nbt.NewLongTag("counter", 123456789))
	lines := nbt.NewListTag("lines", nbt.TagString)
	lines.Add(nbt.NewStringTag("", "一"))
	lines.Add(nbt.NewStringTag("", "two"))
	nested.Set(lines)
	root.Set(nested)

	prepared, err := prepareJENBT(item.DIAMOND_SWORD, root)
	if err != nil {
		t.Fatalf("prepareJENBT(custom tags) error = %v", err)
	}
	requireItemwireNBTEqual(t, prepared, root)

	canonical, err := canonicalizeJENBT(item.DIAMOND_SWORD, prepared)
	if err != nil {
		t.Fatalf("canonicalizeJENBT(custom tags) error = %v", err)
	}
	requireItemwireNBTEqual(t, canonical, root)
}

func itemwireEnchantmentRoot(key string, ids ...int16) *nbt.CompoundTag {
	root := nbt.NewCompoundTag("")
	root.Set(itemwireEnchantmentList(key, ids...))
	return root
}

func itemwireEnchantmentList(key string, ids ...int16) *nbt.ListTag {
	list := nbt.NewListTag(key, nbt.TagCompound)
	for _, id := range ids {
		entry := nbt.NewCompoundTag("")
		entry.Set(nbt.NewShortTag("id", id))
		entry.Set(nbt.NewShortTag("lvl", 3))
		entry.Set(nbt.NewStringTag("custom", "preserved"))
		list.Add(entry)
	}
	return list
}

func itemwireEnchantmentIDs(t *testing.T, root *nbt.CompoundTag, key string) []int16 {
	t.Helper()
	list := root.GetList(key)
	if list == nil {
		t.Fatalf("NBT has no %q list", key)
	}
	ids := make([]int16, list.Len())
	for index := 0; index < list.Len(); index++ {
		entry, ok := list.Get(index).(*nbt.CompoundTag)
		if !ok {
			t.Fatalf("%s[%d] = %T, want CompoundTag", key, index, list.Get(index))
		}
		id, ok := entry.Get("id").(*nbt.ShortTag)
		if !ok {
			t.Fatalf("%s[%d].id = %T, want ShortTag", key, index, entry.Get("id"))
		}
		ids[index] = id.Value().(int16)
	}
	return ids
}

func itemwireEnchantmentLevels(t *testing.T, root *nbt.CompoundTag, key string) []int16 {
	t.Helper()
	list := root.GetList(key)
	if list == nil {
		t.Fatalf("NBT has no %q list", key)
	}
	levels := make([]int16, list.Len())
	for index := 0; index < list.Len(); index++ {
		entry, ok := list.Get(index).(*nbt.CompoundTag)
		if !ok {
			t.Fatalf("%s[%d] = %T, want CompoundTag", key, index, list.Get(index))
		}
		level, ok := entry.Get("lvl").(*nbt.ShortTag)
		if !ok {
			t.Fatalf("%s[%d].lvl = %T, want ShortTag", key, index, entry.Get("lvl"))
		}
		levels[index] = level.Value().(int16)
	}
	return levels
}
