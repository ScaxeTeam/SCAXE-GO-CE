package item

import "github.com/scaxe/scaxe-go/pkg/nbt"

var creativeItems []Item

func InitCreativeItems() {
	if len(creativeItems) > 0 {
		return
	}

	add(66, 0)
	add(27, 0)
	add(28, 0)
	add(126, 0)
	add(4, 0)
	add(98, 0)
	add(98, 1)
	add(98, 2)
	add(98, 3)
	add(48, 0)
	add(5, 0)
	add(5, 1)
	add(5, 2)
	add(5, 3)
	add(5, 4)
	add(5, 5)
	add(45, 0)
	add(1, 0)
	add(1, 1)
	add(1, 2)
	add(1, 3)
	add(1, 4)
	add(1, 5)
	add(1, 6)
	add(3, 0)
	add(243, 0)
	add(2, 0)
	add(110, 0)
	add(82, 0)
	add(172, 0)
	add(159, 0)
	add(159, 1)
	add(159, 2)
	add(159, 3)
	add(159, 4)
	add(159, 5)
	add(159, 6)
	add(159, 7)
	add(159, 8)
	add(159, 9)
	add(159, 10)
	add(159, 11)
	add(159, 12)
	add(159, 13)
	add(159, 14)
	add(159, 15)
	add(24, 0)
	add(24, 1)
	add(24, 2)
	add(179, 0)
	add(179, 1)
	add(179, 2)
	add(12, 0)
	add(12, 1)
	add(13, 0)
	add(139, 0)
	add(139, 1)
	add(17, 0)
	add(17, 1)
	add(17, 2)
	add(17, 3)
	add(162, 0)
	add(162, 1)
	add(112, 0)
	add(87, 0)
	add(88, 0)
	add(7, 0)
	add(67, 0)
	add(53, 0)
	add(134, 0)
	add(135, 0)
	add(136, 0)
	add(163, 0)
	add(164, 0)
	add(108, 0)
	add(128, 0)
	add(180, 0)
	add(109, 0)
	add(114, 0)
	add(156, 0)
	add(44, 0)
	add(44, 3)
	add(111, 0)
	add(158, 0)
	add(158, 1)
	add(158, 2)
	add(158, 3)
	add(158, 4)
	add(158, 5)
	add(44, 4)
	add(44, 1)
	add(182, 0)
	add(44, 5)
	add(44, 6)
	add(44, 7)
	add(155, 0)
	add(155, 2)
	add(155, 1)
	add(263, 0)
	add(263, 1)
	add(264, 0)
	add(265, 0)
	add(266, 0)
	add(388, 0)
	add(280, 0)
	add(281, 0)
	add(287, 0)
	add(288, 0)
	add(318, 0)
	add(334, 0)
	add(415, 0)
	add(337, 0)
	add(353, 0)
	add(16, 0)
	add(15, 0)
	add(14, 0)
	add(56, 0)
	add(21, 0)
	add(73, 0)
	add(129, 0)
	add(153, 0)
	add(41, 0)
	add(42, 0)
	add(57, 0)
	add(22, 0)
	add(173, 0)
	add(133, 0)
	add(152, 0)
	add(406, 0)
	add(49, 0)
	add(79, 0)
	add(174, 0)
	add(80, 0)

	add(78, 0)
	add(20, 0)
	add(89, 0)
	add(106, 0)
	add(65, 0)
	add(19, 0)
	add(50, 0)
	add(102, 0)
	add(325, 0)
	add(325, 1)
	add(325, 8)
	add(325, 10)
	add(339, 0)
	add(340, 0)
	add(262, 0)
	add(352, 0)
	add(324, 0)
	add(427, 0)
	add(428, 0)
	add(429, 0)
	add(430, 0)
	add(431, 0)
	add(330, 0)
	add(395, 0)
	add(96, 0)
	add(167, 0)
	add(85, 0)
	add(85, 1)
	add(85, 2)
	add(85, 3)
	add(85, 4)
	add(85, 5)
	add(113, 0)
	add(107, 0)
	add(183, 0)
	add(184, 0)
	add(185, 0)
	add(187, 0)
	add(186, 0)
	add(101, 0)
	add(355, 0)
	add(47, 0)
	add(323, 0)
	add(321, 0)
	add(389, 0)
	add(58, 0)
	add(245, 0)
	add(54, 0)
	add(146, 0)
	add(61, 0)
	add(379, 0)
	add(380, 0)
	add(25, 0)
	add(46, 0)
	add(121, 0)
	add(120, 0)
	add(145, 0)
	add(145, 4)
	add(145, 8)
	add(37, 0)
	add(38, 0)
	add(38, 1)
	add(38, 2)
	add(38, 3)
	add(38, 4)
	add(38, 5)
	add(38, 6)
	add(38, 7)
	add(38, 8)
	add(175, 0)
	add(175, 1)
	add(175, 2)
	add(175, 3)
	add(175, 4)
	add(175, 5)
	add(39, 0)
	add(40, 0)
	add(99, 14)
	add(100, 14)
	add(99, 0)
	add(99, 15)
	add(81, 0)
	add(103, 0)
	add(86, 0)
	add(91, 0)
	add(30, 0)
	add(170, 0)
	add(338, 0)
	add(296, 0)
	add(31, 1)
	add(31, 2)
	add(32, 0)
	add(6, 0)
	add(6, 1)
	add(6, 2)
	add(6, 3)
	add(6, 4)
	add(6, 5)
	add(18, 0)
	add(18, 1)
	add(18, 2)
	add(18, 3)
	add(161, 0)
	add(161, 1)
	add(295, 0)
	add(361, 0)
	add(362, 0)
	add(458, 0)
	add(344, 0)
	add(260, 0)
	add(322, 0)
	add(466, 0)
	add(349, 0)
	add(460, 0)
	add(461, 0)
	add(462, 0)
	add(350, 0)
	add(463, 0)
	add(367, 0)
	add(282, 0)
	add(297, 0)
	add(319, 0)
	add(320, 0)
	add(365, 0)
	add(366, 0)
	add(363, 0)
	add(364, 0)
	add(360, 0)
	add(391, 0)
	add(392, 0)
	add(393, 0)
	add(394, 0)
	add(457, 0)
	add(354, 0)

	add(357, 0)
	add(400, 0)
	add(411, 0)
	add(412, 0)
	add(413, 0)
	add(378, 0)
	add(369, 0)
	add(371, 0)
	add(396, 0)
	add(382, 0)
	add(414, 0)
	add(370, 0)
	add(341, 0)
	add(377, 0)
	add(372, 0)
	add(289, 0)
	add(331, 0)
	add(348, 0)
	add(375, 0)
	add(376, 0)
	add(397, 0)
	add(397, 1)
	add(397, 2)
	add(397, 3)
	add(397, 4)
	add(261, 0)
	add(346, 0)
	add(259, 0)
	add(359, 0)
	add(347, 0)
	add(345, 0)
	add(328, 0)
	add(342, 0)
	add(408, 0)
	add(407, 0)
	add(333, 0)
	add(333, 1)
	add(333, 2)
	add(333, 3)
	add(333, 4)
	add(333, 5)
	add(390, 0)
	add(383, 15)
	add(383, 10)
	add(383, 11)
	add(383, 12)
	add(383, 13)
	add(383, 14)
	add(383, 22)
	add(383, 16)
	add(383, 19)
	add(383, 18)
	add(383, 33)
	add(383, 38)
	add(383, 39)
	add(383, 34)
	add(383, 37)
	add(383, 35)
	add(383, 32)
	add(383, 36)
	add(383, 17)
	add(383, 40)
	add(383, 45)
	add(383, 42)
	add(383, 41)
	add(383, 43)
	add(384, 0)
	add(268, 0)
	add(290, 0)
	add(269, 0)
	add(270, 0)
	add(271, 0)
	add(272, 0)
	add(291, 0)
	add(273, 0)
	add(274, 0)
	add(275, 0)
	add(267, 0)
	add(292, 0)
	add(256, 0)
	add(257, 0)
	add(258, 0)
	add(276, 0)
	add(293, 0)
	add(277, 0)
	add(278, 0)
	add(279, 0)
	add(283, 0)
	add(294, 0)
	add(284, 0)
	add(285, 0)
	add(286, 0)
	add(298, 0)
	add(299, 0)
	add(300, 0)
	add(301, 0)
	add(302, 0)
	add(303, 0)
	add(304, 0)
	add(305, 0)
	add(306, 0)
	add(307, 0)
	add(308, 0)
	add(309, 0)
	add(310, 0)
	add(311, 0)
	add(312, 0)
	add(313, 0)
	add(314, 0)
	add(315, 0)
	add(316, 0)
	add(317, 0)
	add(69, 0)
	add(123, 0)
	add(76, 0)
	add(72, 0)
	add(70, 0)
	add(147, 0)
	add(148, 0)
	add(143, 5)
	add(77, 5)
	add(151, 0)
	add(131, 0)
	add(356, 0)
	add(404, 0)
	add(23, 3)
	add(125, 3)
	add(410, 0)
	add(332, 0)
	add(52, 0)
	add(116, 0)
	add(165, 0)

	for _, ench := range creativeBookEnchantments {
		addEnchantedBook(ench.id, ench.level)
	}

	add(35, 0)
	add(35, 8)
	add(35, 7)
	add(35, 15)
	add(35, 12)
	add(35, 14)
	add(35, 1)
	add(35, 4)
	add(35, 5)
	add(35, 13)
	add(35, 9)
	add(35, 3)
	add(35, 11)
	add(35, 10)
	add(35, 2)
	add(35, 6)

	add(171, 0)
	add(171, 8)
	add(171, 7)
	add(171, 15)
	add(171, 12)
	add(171, 14)
	add(171, 1)
	add(171, 4)
	add(171, 5)
	add(171, 13)
	add(171, 9)
	add(171, 3)
	add(171, 11)
	add(171, 10)
	add(171, 2)
	add(171, 6)

	add(351, 0)
	add(351, 8)
	add(351, 7)
	add(351, 15)
	add(351, 12)
	add(351, 14)
	add(351, 1)
	add(351, 4)
	add(351, 5)
	add(351, 13)
	add(351, 9)
	add(351, 3)
	add(351, 11)
	add(351, 10)
	add(351, 2)
	add(351, 6)

	add(374, 0)
	for i := 0; i <= 35; i++ {
		add(373, i)
	}

	for i := 0; i <= 35; i++ {
		add(438, i)
	}
}

func add(id, meta int) {
	creativeItems = append(creativeItems, NewItem(id, meta, 1))
}

func addEnchantedBook(enchantID, level int) {
	it := NewItem(403, 0, 1)
	root := nbt.NewCompoundTag("")
	enchantments := nbt.NewListTag("ench", nbt.TagCompound)
	enchantment := nbt.NewCompoundTag("")
	enchantment.Set(nbt.NewShortTag("id", int16(enchantID)))
	enchantment.Set(nbt.NewShortTag("lvl", int16(level)))
	enchantments.Add(enchantment)
	root.Set(enchantments)
	it.SetNBT(root)
	creativeItems = append(creativeItems, it)
}

type creativeBookEnchant struct {
	id    int
	level int
}

var creativeBookEnchantments = []creativeBookEnchant{
	{id: 0, level: 1},
	{id: 0, level: 2},
	{id: 0, level: 3},
	{id: 0, level: 4},
	{id: 1, level: 1},
	{id: 1, level: 2},
	{id: 1, level: 3},
	{id: 1, level: 4},
	{id: 2, level: 1},
	{id: 2, level: 2},
	{id: 2, level: 3},
	{id: 2, level: 4},
	{id: 3, level: 1},
	{id: 3, level: 2},
	{id: 3, level: 3},
	{id: 3, level: 4},
	{id: 4, level: 1},
	{id: 4, level: 2},
	{id: 4, level: 3},
	{id: 4, level: 4},
	{id: 5, level: 1},
	{id: 5, level: 2},
	{id: 5, level: 3},
	{id: 6, level: 1},
	{id: 6, level: 2},
	{id: 6, level: 3},
	{id: 7, level: 1},
	{id: 7, level: 2},
	{id: 7, level: 3},
	{id: 8, level: 1},
	{id: 9, level: 1},
	{id: 9, level: 2},
	{id: 9, level: 3},
	{id: 9, level: 4},
	{id: 9, level: 5},
	{id: 10, level: 1},
	{id: 10, level: 2},
	{id: 10, level: 3},
	{id: 10, level: 4},
	{id: 10, level: 5},
	{id: 11, level: 1},
	{id: 11, level: 2},
	{id: 11, level: 3},
	{id: 11, level: 4},
	{id: 11, level: 5},
	{id: 12, level: 1},
	{id: 12, level: 2},
	{id: 13, level: 1},
	{id: 13, level: 2},
	{id: 14, level: 1},
	{id: 14, level: 2},
	{id: 14, level: 3},
	{id: 15, level: 1},
	{id: 15, level: 2},
	{id: 15, level: 3},
	{id: 15, level: 4},
	{id: 15, level: 5},
	{id: 16, level: 1},
	{id: 17, level: 1},
	{id: 17, level: 2},
	{id: 17, level: 3},
	{id: 18, level: 1},
	{id: 18, level: 2},
	{id: 18, level: 3},
	{id: 19, level: 1},
	{id: 19, level: 2},
	{id: 19, level: 3},
	{id: 19, level: 4},
	{id: 19, level: 5},
	{id: 20, level: 1},
	{id: 20, level: 2},
	{id: 21, level: 1},
	{id: 22, level: 1},
	{id: 23, level: 1},
	{id: 23, level: 2},
	{id: 23, level: 3},
	{id: 24, level: 1},
	{id: 24, level: 2},
	{id: 24, level: 3},
}

func enchantedBookNBT(enchantID, level int) []byte {
	return []byte{
		0x0a, 0x00, 0x00,
		0x09, 0x04, 0x00, 'e', 'n', 'c', 'h',
		0x0a, 0x01, 0x00, 0x00, 0x00,
		0x02, 0x02, 0x00, 'i', 'd', byte(enchantID), byte(enchantID >> 8),
		0x02, 0x03, 0x00, 'l', 'v', 'l', byte(level), byte(level >> 8),
		0x00, 0x00,
	}
}

func GetCreativeItems() []Item {
	if len(creativeItems) == 0 {
		InitCreativeItems()
	}
	items := make([]Item, len(creativeItems))
	for index := range creativeItems {
		items[index] = creativeItems[index].Clone()
	}
	return items
}

func AddCreativeItem(it Item) {
	creativeItems = append(creativeItems, it.Clone())
}

func ClearCreativeItems() {
	creativeItems = nil
}
