package caption

import "strings"

type Link struct {
	Opening      int
	Start, Count int
	Target, Text string
	Literal      bool
	Simple       bool
}

type LinkDocument struct {
	Plain    string
	Links    []Link
	Enabled  bool
	Balanced bool
}

func PrepareLinks(text string) LinkDocument {
	capture := linkCapture{current: -1, balanced: true}
	_, plain := formatStyled(text, 1, false, nil, nil, nil, &capture, colorAsWritten)
	doc := LinkDocument{Plain: plain, Balanced: capture.balanced}
	if !capture.balanced {
		return doc
	}
	for _, record := range capture.records {
		if record.Count > 0 {
			doc.Links = append(doc.Links, record.Link)
		}
	}

	i := strings.Index(text, "<link")
	if i >= 0 && i+5 < len(text) && !strings.Contains(text, "<img=") {
		doc.Enabled = text[i+5] == '=' || text[i+5] == '>'
	}
	return doc
}

type capturedLink struct {
	Link
	byteStart int
}
type linkCapture struct {
	records  []capturedLink
	current  int
	units    int
	balanced bool
}

func (c *linkCapture) text(text string) {
	for _, r := range text {
		c.units++
		if r > 0xffff {
			c.units++
		}
		if c.current >= 0 && (r == '\t' || r == 0) {
			c.records[c.current].Simple = false
		}
	}
}
func (c *linkCapture) tag(tag string) {
	if tag == "/link" {
		if c.current < 0 {
			c.balanced = false
		}
		return
	}
	if c.current >= 0 {

		c.records[c.current].Simple = false
		if tag == "link=" {
			c.balanced = false
		}
	}
}
func (c *linkCapture) open(opening int, operand string, byteStart int) {
	target, valid := linkString(operand)
	c.current = len(c.records)
	c.records = append(c.records, capturedLink{
		Link:      Link{Opening: opening, Start: c.units, Target: target, Literal: target == "literal", Simple: valid},
		byteStart: byteStart,
	})
}
func (c *linkCapture) close(plain string) {
	if c.current < 0 {
		c.balanced = false
		return
	}
	r := &c.records[c.current]
	r.Count = c.units - r.Start
	r.Text = plain[r.byteStart:]
	if r.Literal {
		r.Target = r.Text
	}
	c.current = -1
}

func linkString(operand string) (string, bool) {
	if operand == "" {
		return "", true
	}
	if operand[0] == '\'' || operand[0] == '"' {
		end := strings.IndexByte(operand[1:], operand[0])
		if end < 0 || strings.Trim(operand[end+2:], " ") != "" {
			return "", false
		}
		return operand[1 : end+1], true
	}
	if len(operand) >= 2 && (operand[0] == 'i' || operand[0] == 'I') && (operand[1] == 'd' || operand[1] == 'D') {
		return "", false
	}
	target, rest, extra := strings.Cut(operand, " ")
	if extra && strings.Trim(rest, " ") != "" {
		return "", false
	}
	return target, true
}
