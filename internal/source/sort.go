package source

import (
	"sort"

	"memtgbot/internal/meme"
)

func sortMemes(items []meme.Meme) {
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].Score > items[j].Score
	})
}
