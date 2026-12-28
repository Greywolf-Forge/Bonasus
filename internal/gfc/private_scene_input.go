package gfc

import "errors"

type PrivateScenePointer struct {
	Kind                PrivateScenePointerKind
	Value               int32
	X, Y                int32
	CandidateActivation bool
}

type PrivateScenePointerKind uint8

const (
	PrivateScenePointerDown PrivateScenePointerKind = iota + 1
	PrivateScenePointerUp
	PrivateScenePointerMove
	PrivateScenePointerWheel
	PrivateScenePointerEnter
	PrivateScenePointerLeave
)

type PrivateScenePointerResult struct {
	Consumed, ActivationAllowed bool
}

type privateSceneInputReceipt struct {
	owner      *Owner
	frame      *Frame
	screen     uint64
	control    int
	activation uint64
	allocation uint64
	pointer    PrivateScenePointer
	modifiers  PointerModifiers
	result     PrivateScenePointerResult
	spent      bool
}

func (o *Owner) PrivateSceneInput(input Input) (*ScreenEvent, PrivateScenePointerResult, error) {
	var result PrivateScenePointerResult
	if o == nil || !o.active || input.PrivateScene == nil {
		return nil, result, errors.New("private pointer requires an active GFC transaction and its typed payload")
	}
	if input.Key != nil || input.Minimap != nil || input.MovieCause != 0 || input.FormShown != nil || input.Cell != nil || input.Link != nil || input.Alternate || input.CloseFromEdit != nil || input.CancelForm {
		return nil, result, errors.New("private pointer cannot share a different input variant")
	}
	pointer := *input.PrivateScene
	input.PrivateScene = &pointer
	switch pointer.Kind {
	case PrivateScenePointerDown, PrivateScenePointerUp:
		if pointer.Value < 0 || pointer.Value > 2 {
			return nil, result, errors.New("private pointer has an unsupported source button ordinal")
		}
	case PrivateScenePointerMove, PrivateScenePointerWheel, PrivateScenePointerEnter, PrivateScenePointerLeave:
	default:
		return nil, result, errors.New("private pointer has no admitted source event kind")
	}
	screen, widget, err := o.privateSceneInputTarget(input, pointer)
	if err != nil {
		return nil, result, err
	}
	m := o.privateModels
	if m == nil || m.Pointer == nil {
		return nil, result, errors.New("private pointer has no bound SDK receiver")
	}
	if m.failure != nil {
		return nil, result, m.failure
	}

	applied, result, err := m.Pointer(input.Frame, screen.handle, widget, pointer)
	if applied {
		m.changed = true
	}
	if err == nil && !applied {
		err = errors.New("private pointer was not accepted by its physical owner")
	}
	if err != nil {
		m.failure = err
		return nil, result, o.activity.reject(err)
	}
	receipt := privateSceneInputReceipt{
		owner: o, frame: input.Frame, screen: screen.handle, control: input.Control,
		activation: screen.activation, allocation: widget.allocation,
		pointer: pointer, modifiers: input.Pointer, result: result,
	}
	event, err := o.privateSceneActivation(input, &receipt)
	return event, result, err
}

func (o *Owner) privateSceneInputTarget(input Input, pointer PrivateScenePointer) (*Screen, ScreenWidget, error) {
	old, now, before, shown, err := o.view.Load().screenInputPair(input)
	if err != nil {
		return nil, ScreenWidget{}, err
	}
	hover := pointer.Kind == PrivateScenePointerEnter || pointer.Kind == PrivateScenePointerLeave
	if !privateSceneWidget(before) || !privateSceneWidget(shown) || !sameWidgetBranch(old, now, before, shown, hover) {
		return nil, ScreenWidget{}, ErrRetiredScreenInput
	}

	live, _ := o.findScreen(input.Dialog)
	if live == nil || !live.Active || live.activation != now.activation {
		return nil, ScreenWidget{}, ErrRetiredScreenInput
	}
	index := live.inputSlot(input.Control, before)
	if index < 0 {
		return nil, ScreenWidget{}, ErrRetiredScreenInput
	}
	widget := live.Widgets[index]
	if !privateSceneWidget(widget) || !sameWidgetBranch(now, live, shown, widget, hover) {
		return nil, ScreenWidget{}, ErrRetiredScreenInput
	}
	return live, widget, nil
}

func privateSceneWidget(widget ScreenWidget) bool {
	if widget.Kind == "Leaderhead" || widget.Kind == "ModelMovie" || widget.HasUnitPortraitInvocation() {
		return widget.UsesSDKPrivateScene()
	}
	return widget.Kind == "ModelGraphic" && widget.Model != nil && widget.Model.Ship == nil
}

func (o *Owner) privateSceneActivation(input Input, receipt *privateSceneInputReceipt) (*ScreenEvent, error) {
	if receipt == nil || receipt.spent {
		return nil, ErrRetiredScreenInput
	}
	receipt.spent = true
	if !o.active || receipt.owner != o || input.Frame != receipt.frame || input.Dialog != receipt.screen || input.Control != receipt.control || input.PrivateScene == nil || *input.PrivateScene != receipt.pointer || input.Pointer != receipt.modifiers {
		return nil, ErrRetiredScreenInput
	}
	if !receipt.pointer.CandidateActivation || receipt.result.Consumed || !receipt.result.ActivationAllowed {
		return nil, nil
	}
	screen, widget, err := o.privateSceneInputTarget(input, receipt.pointer)
	if err != nil {
		return nil, err
	}
	if screen.activation != receipt.activation || widget.allocation != receipt.allocation {
		return nil, ErrRetiredScreenInput
	}

	return o.ScreenInput(input)
}
