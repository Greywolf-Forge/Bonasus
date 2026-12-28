package gametext

import "strings"

type LinkTags struct {
	Open, Close, Replacement string
}

func (tags LinkTags) expand(value string) string {
	if tags.Open == "" || tags.Close == "" {
		return value
	}
	value = replaceLinkTags(value, tags.Open, tags.Replacement, true)
	return replaceLinkTags(value, tags.Close, tags.Replacement, false)
}

func replaceLinkTags(value, prefix, endTag string, opening bool) string {
	at := strings.Index(value, prefix)
	if at < 0 {
		return value
	}
	var out strings.Builder
	var tail string
	for at >= 0 {
		out.WriteString(value[:at])
		value = value[at:]
		end := strings.IndexByte(value, ']')
		if end < 0 {
			break
		}
		token := value[:end+1]
		replacement := endTag
		if opening {
			_, target, found := strings.Cut(token[:end], "=")
			if !found {
				break
			}
			replacement = "<link='" + target + "'>"
			if tail == "" {

				tail = value
			}
		}
		out.WriteString(replacement)
		value = value[end+1:]
		at = strings.Index(value, prefix)
	}
	if opening && at >= 0 && tail != "" {
		qualified := tail[:len(tail)-len(value)]
		for {
			i := strings.Index(qualified, prefix)
			if i < 0 {
				break
			}
			qualified = qualified[i:]
			end := strings.IndexByte(qualified, ']')
			token := qualified[:end+1]
			_, target, _ := strings.Cut(token[:end], "=")
			value = strings.ReplaceAll(value, token, "<link='"+target+"'>")
			qualified = qualified[end+1:]
		}
	}
	out.WriteString(value)
	return out.String()
}
