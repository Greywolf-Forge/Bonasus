package gametext

import (
	"fmt"
	"strings"
)

var literalTags = map[string]string{
	"[NEWLINE]": "\n", "[SPACE]": " ", "[TAB]": "<tab>",
	"[BOLD]": "<b>", "[\\BOLD]": "</b>",
	"[H1]": "\n<font=4b>", "[\\H1]": "</font>\n",
	"[H2]": "\n<font=3b>", "[\\H2]": "</font>\n",
}

func (c *Catalog) BindSymbols(symbols map[string]string, font FontSymbols, links LinkTags) error {
	if len(symbols) == 0 || len(font) == 0 || links.Open == "" || links.Close == "" || c.symbols != nil {
		return fmt.Errorf("symbolic tags require one completed SDK mapping")
	}
	c.symbols = symbols
	c.font = font
	c.links = links
	return nil
}

func (c *Catalog) Symbol(key string) (string, error) {
	value, ok := c.symbols[key]
	if !ok {
		return "", fmt.Errorf("SDK translator has no registered symbol %q", key)
	}
	return value, nil
}

func (c *Catalog) template(key string, noSubs bool) (string, error) {
	return c.actorTemplate(key, noSubs, false)
}

func (entry Entry) templateText() string {
	text := strings.ReplaceAll(entry.Value, "&", "&amp;")
	text = strings.ReplaceAll(text, "<", "&lt;")
	return strings.ReplaceAll(text, ">", "&gt;")
}

func (c *Catalog) actorTemplate(key string, noSubs, actors bool) (string, error) {
	entry, known := c.Lookup(key)
	value := key
	if known {
		value = entry.templateText()
	}
	if !known && noSubs {
		return value, nil
	}
	return c.actorPhase0(key, value, actors)
}

func (c *Catalog) phase0(key, value string) (string, error) {
	return c.actorPhase0(key, value, false)
}
func (c *Catalog) actorPhase0(key, value string, actors bool) (string, error) {
	if !strings.Contains(value, "[") {
		return c.links.expand(value), nil
	}
	var out strings.Builder
	paragraphUnits := 0
	for {
		at := strings.IndexByte(value, '[')
		if at < 0 {
			out.WriteString(value)
			break
		}
		out.WriteString(value[:at])
		value = value[at:]
		end := strings.IndexByte(value, ']')
		if end < 0 {
			out.WriteString(value)
			break
		}
		token := value[:end+1]
		switch {
		case strings.HasPrefix(token, "[COLOR_") || strings.HasPrefix(token, "[ICON_"):
			if c.symbols == nil {
				return "", fmt.Errorf("translation %q requires the SDK symbolic tag table for %s", key, token)
			}
			if resolved, ok := c.symbols[token]; ok {
				out.WriteString(resolved)
			} else {
				out.WriteString(token)
			}
		case strings.HasPrefix(token, "[PARAGRAPH"):
			lines, tabs, e := paragraphCounts(token)
			if e != nil {
				return "", fmt.Errorf("translation %q: %w", key, e)
			}
			if lines == 0 && tabs == 0 {
				out.WriteString(token)
				break
			}

			const providerUnits = 1024 * 1024
			remaining := providerUnits - paragraphUnits
			if lines > remaining || tabs > (remaining-lines)/len("<tab>") {
				return "", fmt.Errorf("expanded paragraph in %q exceeds SDK text capacity", key)
			}
			paragraphUnits += lines + tabs*len("<tab>")
			out.WriteString(strings.Repeat("\n", lines))
			out.WriteString(strings.Repeat("<tab>", tabs))
		case strings.HasPrefix(token, "[OUR") || strings.HasPrefix(token, "[CT_"):
			if !actors {
				return "", fmt.Errorf("translation %q requires unresolved markup %s", key, token)
			}
			out.WriteString(token)
		default:
			if resolved, ok := literalTags[token]; ok {
				out.WriteString(resolved)
			} else {

				out.WriteByte('[')
				value = value[1:]
				continue
			}
		}
		value = value[end+1:]
	}
	return c.links.expand(out.String()), nil
}
