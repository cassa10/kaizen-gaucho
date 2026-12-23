package area

import (
	_ "embed"
	"strings"
)

// Secuencias fully-qualified por grupo, con Emoji 16 a 18 al final de cada
// grupo para los dispositivos que todavía no tienen los glifos recientes.
// https://www.unicode.org/Public/18.0.0/emoji/emoji-test.txt (LICENSE-UNICODE.txt).
//
//go:embed emoji.txt
var emojiData string

var EmojiGroups = make(map[string][]string)
var canonicalEmoji = make(map[string]string)

func init() {
	for line := range strings.Lines(emojiData) {
		group, values, _ := strings.Cut(line, "|")
		emojis := strings.Fields(values)
		EmojiGroups[group] = emojis
		for _, emoji := range emojis {
			canonicalEmoji[emojiKey(emoji)] = emoji
		}
	}
}

// CanonicalEmoji devuelve la forma completa del emoji del catálogo, recortando los espacios de los extremos.
func CanonicalEmoji(value string) (string, bool) {
	emoji, ok := canonicalEmoji[emojiKey(strings.TrimSpace(value))]
	return emoji, ok
}

// Algunos teclados omiten el selector de presentación al copiar, por ejemplo en ❤.
func emojiKey(emoji string) string {
	return strings.ReplaceAll(emoji, "\ufe0f", "")
}
