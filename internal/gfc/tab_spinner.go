package gfc

import (
	"errors"
	"fmt"
	"math"
)

type TabSpinBox struct {
	SpinBox
	Width, Precision int32
}

func spinNumber(raw any) (float32, error) {
	var number float64
	switch v := raw.(type) {
	case bool:
		if v {
			return 1, nil
		}
		return 0, nil
	case int32:
		number = float64(v)
	case uint32:
		number = float64(v)
	case float64:
		number = v
	default:
		return 0, fmt.Errorf("invalid spinner number %T", raw)
	}
	if math.IsNaN(number) || math.Abs(number) > math.MaxFloat32 {
		return 0, errors.New("spinner requires a finite binary32")
	}
	return float32(number), nil
}

func (o *Owner) tabSpin(n *Node, args []any) error {
	spin := &TabSpinBox{Width: args[9].(int32), Precision: args[10].(int32)}
	for i, dest := range []*float32{&spin.Minimum, &spin.Maximum, &spin.Increment, &spin.Value} {
		v, e := spinNumber(args[5+i])
		if e != nil {
			return e
		}
		*dest = v
	}
	if spin.Minimum > spin.Maximum {
		return errors.New("inverted spinner range")
	}
	n.Spin = spin
	return o.applyNamedStyle(&n.NamedStyle, "SF_Control_StandardSpinBox_Style")
}

func (o *Owner) TabNumber(id uint64, method string, args []any) (float32, error) {
	if (method != "getValue" && method != "getRadioValue") || !o.active || len(args) != 1 {
		return 0, errors.New("Tab numeric query needs a transaction and a name")
	}
	name, ok := args[0].(string)
	if !ok {
		return 0, errors.New("Tab numeric query needs a control name")
	}
	d := o.readDialog(id)
	if d == nil {
		return 0, nil
	}
	if method == "getValue" {
		if slot := d.namedSlot(name, false); slot >= 0 && d.Nodes[slot].Spin != nil {
			return d.Nodes[slot].Spin.Value, nil
		}
	}
	return float32(d.namedNumber(name, method == "getRadioValue")), nil
}
