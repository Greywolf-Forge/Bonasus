package window

import "bonasusx5/internal/gfc/caption"

func screenRichText(text string, justify int32) string {
	formatted, _ := caption.Format(text, justify)
	return formatted
}

func screenCaption(text string, justify int32) (string, string) {
	return caption.Format(text, justify)
}
