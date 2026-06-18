package meme

type MediaKind string

const (
	MediaKindPhoto     MediaKind = "photo"
	MediaKindAnimation MediaKind = "animation"
	MediaKindVideo     MediaKind = "video"
	MediaKindAlbum     MediaKind = "album"
)

const AlbumMaxItems = 10

type Meme struct {
	ID        string
	Title     string
	Subreddit string
	Permalink string
	MediaURL  string
	MediaURLs []string // populated when Kind == MediaKindAlbum
	Kind      MediaKind
	Score     int
}
