// SPDX-License-Identifier: MIT
package nap

type CurrentAlphaAccumulatorTerminalOwner interface {
	FinishAlphaAccumulatorRelease(CurrentAlphaAccumulatorReference) error
}

type currentAlphaAccumulatorTerminal struct {
	owner                        CurrentAlphaAccumulatorTerminalOwner
	entered, executing, complete bool
}

func (r CurrentAlphaAccumulatorReference) BindDerivedTerminal(owner CurrentAlphaAccumulatorTerminalOwner) error {
	a, err := r.live()
	if err != nil {
		return err
	}
	if owner == nil || a.process == nil || a.life.kind != "NiAlphaAccumulator" || a.life.snapshot ||
		a.life.references != 0 || a.life.phase != 0 || a.derivedTerminal != nil {
		return unsupportedCurrent("AlphaAccumulator terminal binding requires its unbound physical raw-ref0 constructor")
	}
	a.derivedTerminal = &currentAlphaAccumulatorTerminal{owner: owner}
	return nil
}

func (r CurrentAlphaAccumulatorReference) FinishBaseTerminal() error {
	a := r.value
	if a == nil || a.life.snapshot || !a.life.terminal || a.life.references != 0 ||
		a.derivedTerminal == nil || !a.derivedTerminal.executing {
		return unsupportedCurrent("AlphaAccumulator base terminal requires its executing derived last-owner call")
	}
	return a.destroyBase()
}

func (a *currentAlphaAccumulator) finishTerminal() error {
	call := a.derivedTerminal
	if call == nil {
		return a.destroy()
	}
	if call.complete {
		return nil
	}
	if !a.life.terminal || a.life.references != 0 || a.life.snapshot || call.executing {
		return unsupportedCurrent("AlphaAccumulator derived terminal has no available last-owner call")
	}
	call.entered, call.executing = true, true
	defer func() { call.executing = false }()
	if err := call.owner.FinishAlphaAccumulatorRelease(CurrentAlphaAccumulatorReference{value: a}); err != nil {
		return err
	}
	if a.life.phase != 4 {
		return unsupportedCurrent("AlphaAccumulator derived owner returned before its inherited base terminal")
	}

	a.life.retired, call.complete = true, true
	return nil
}
