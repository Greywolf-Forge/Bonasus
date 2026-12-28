package gametext

import "strings"

type ActorWord func(field string, form int) (string, bool, error)

func (c *Catalog) PythonActorText(key string, args []Argument, word ActorWord) (string, error) {
	return c.formatActors(key, args, true, word)
}

func actorFragment(src string, word ActorWord) (string, error) {
	if word == nil || !strings.Contains(src, "[") {
		return src, nil
	}
	var out strings.Builder
	for {
		start := strings.IndexByte(src, '[')
		if start < 0 {
			break
		}
		out.WriteString(src[:start])
		src = src[start:]
		if !strings.HasPrefix(src, "[OUR_") && !strings.HasPrefix(src, "[CT_") {
			out.WriteByte('[')
			src = src[1:]
			continue
		}
		end := strings.IndexByte(src, ']')
		if end < 0 {
			break
		}
		field, suffix, _ := strings.Cut(src[:end], ":")
		form := 0
		if len(suffix) > 0 && suffix[0] >= '0' && suffix[0] <= '9' {
			form = int(suffix[0] - '0')
		}
		v, ok, err := word(field, form)
		if err != nil {
			return "", err
		}
		if !ok {
			v = src[:end+1]
		}
		out.WriteString(v)
		src = src[end+1:]
	}
	out.WriteString(src)
	return out.String(), nil
}
