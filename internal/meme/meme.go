package meme

type MediaKind string

const (
	MediaKindPhoto     MediaKind = "photo"
	MediaKindAnimation MediaKind = "animation"
)

type Meme struct {
	ID        string
	Title     string
	Subreddit string
	Permalink string
	MediaURL  string
	Kind      MediaKind
	Score     int
}
