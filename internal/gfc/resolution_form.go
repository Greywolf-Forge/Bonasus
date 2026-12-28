package gfc

import "time"

type FormShown struct {
	Serial  uint64
	At      time.Time
	Expired bool
	Failed  bool
}

func (i Input) IsResolutionDecision() bool {
	if i.Frame == nil {
		return false
	}
	f, ok := i.Frame.forms[i.Dialog]
	return ok && f.ResolutionDecision
}

func (f *Frame) SDKForms() []PopupForm {
	rows := f.Forms()
	out := rows[:0]
	for _, f := range rows {
		if !f.ResolutionDecision {
			out = append(out, f)
		}
	}
	return out
}

func (o *Owner) SetResolutionForm(serial uint64, client [2]int32, text [3]string) error {
	rows := o.Snapshot().SDKForms()
	if serial != 0 {
		q := PopupForm{Serial: serial, ResolutionDecision: true, DecisionClient: client, Content: []PopupElement{{Kind: "Body", Text: text[0], Align: 1}}}
		q.AddButton(PopupButton{Text: text[1], ID: 0, Justify: 1})
		q.AddButton(PopupButton{Text: text[2], ID: 1, Justify: 1})
		rows = append(rows, q)
	}
	return o.replaceForms(rows)
}
