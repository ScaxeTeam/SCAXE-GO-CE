package item

import "testing"

func TestCreativeItemsMatchScaxe014Order(t *testing.T) {
	ClearCreativeItems()
	items := GetCreativeItems()

	if len(items) != 599 {
		t.Fatalf("creative item count = %d, want 599", len(items))
	}

	checks := map[int][2]int{
		0:   {66, 0},
		1:   {27, 0},
		2:   {28, 0},
		3:   {126, 0},
		398: {165, 0},
		399: {403, 0},
		477: {403, 0},
		478: {35, 0},
		526: {374, 0},
		527: {373, 0},
		562: {373, 35},
		563: {438, 0},
		598: {438, 35},
	}
	for index, want := range checks {
		got := items[index]
		if got.ID != want[0] || got.Meta != want[1] {
			t.Fatalf("creative item %d = %d:%d, want %d:%d", index, got.ID, got.Meta, want[0], want[1])
		}
	}
}

func TestCreativeEnchantedBooksCarryScaxeNBT(t *testing.T) {
	ClearCreativeItems()
	items := GetCreativeItems()

	firstBookNBT := items[399].GetCompoundTagBytes()
	wantFirstBookNBT := enchantedBookNBT(0, 1)
	if string(firstBookNBT) != string(wantFirstBookNBT) {
		t.Fatalf("first enchanted book NBT mismatch: got %v want %v", firstBookNBT, wantFirstBookNBT)
	}

	lastBookNBT := items[477].GetCompoundTagBytes()
	wantLastBookNBT := enchantedBookNBT(24, 3)
	if string(lastBookNBT) != string(wantLastBookNBT) {
		t.Fatalf("last enchanted book NBT mismatch: got %v want %v", lastBookNBT, wantLastBookNBT)
	}
}
