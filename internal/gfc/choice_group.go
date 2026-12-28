package gfc

import (
	"errors"
	"slices"
)

type ChoiceGroup struct {
	value   int32
	members []*ChoiceMember
}

type ChoiceHooks struct {
	Current    func() (bool, error)
	Project    func(logicalSelected, eventHint bool) error
	OnToggle   func(value int32) error
	OnUIToggle func(value int32) error
}

type ChoiceMember struct {
	choice              int32
	group               *ChoiceGroup
	hooks               ChoiceHooks
	retired, suppressed bool
}

func NewChoiceMember(choice int32, hooks ChoiceHooks) *ChoiceMember {
	return &ChoiceMember{choice: choice, hooks: hooks}
}

func NewChoiceGroup(first *ChoiceMember) (*ChoiceGroup, error) {
	if first == nil || first.group != nil {
		return nil, errors.New("choice group requires an unattached first member")
	}
	live, err := first.current()
	if err != nil {
		return nil, err
	}
	if !live {
		return nil, errors.New("choice group first member is retired")
	}
	g := &ChoiceGroup{value: first.choice, members: []*ChoiceMember{first}}
	first.group = g
	return g, nil
}

func (g *ChoiceGroup) Value() int32   { return g.value }
func (m *ChoiceMember) Choice() int32 { return m.choice }
func (m *ChoiceMember) Selected() bool {
	return m != nil && !m.retired && m.group != nil && m.group.value == m.choice
}

func (m *ChoiceMember) current() (bool, error) {
	if m == nil || m.retired {
		return false, nil
	}
	if m.hooks.Current != nil {
		live, err := m.hooks.Current()
		return live && !m.retired, err
	}
	return true, nil
}

func (m *ChoiceMember) call(use func() error) (bool, error) {
	live, err := m.current()
	if err != nil || !live {
		return live, err
	}
	if use != nil {
		err = use()
	}
	live, after := m.current()
	return live, errors.Join(err, after)
}
func (m *ChoiceMember) project(hint bool) (bool, error) {
	return m.call(func() error {
		if m.hooks.Project == nil {
			return nil
		}
		return m.hooks.Project(m.Selected(), hint)
	})
}
func (m *ChoiceMember) emit(use func(int32) error, value int32) (bool, error) {
	return m.call(func() error {
		if use == nil {
			return nil
		}
		return use(value)
	})
}

func (m *ChoiceMember) Refresh() error {
	_, err := m.project(false)
	return err
}

func (m *ChoiceMember) Attach(g *ChoiceGroup) error {
	if g == nil {
		return errors.New("choice member requires a group")
	}
	live, err := m.current()
	if err != nil {
		return err
	}
	if !live {
		return errors.New("cannot attach retired choice member")
	}
	if m.group == g {
		return nil
	}
	m.Detach()
	m.group = g
	g.members = append(g.members, m)
	return m.notify(g.value)
}

func (m *ChoiceMember) Detach() {
	if m == nil || m.group == nil {
		return
	}
	g := m.group
	m.group = nil
	if i := slices.Index(g.members, m); i >= 0 {
		g.members = slices.Delete(g.members, i, i+1)
	}
}
func (m *ChoiceMember) Retire() {
	if m == nil {
		return
	}
	m.retired = true
	m.Detach()
}

func (g *ChoiceGroup) SetValue(value int32) error {
	g.value = value
	snapshot := append([]*ChoiceMember(nil), g.members...)
	for _, m := range snapshot {
		if m.group != g || m.retired {
			continue
		}
		if err := m.notify(value); err != nil {
			return err
		}
	}
	return nil
}
func (m *ChoiceMember) notify(value int32) error {
	if m.suppressed {
		return nil
	}
	live, err := m.project(value == m.choice)
	if err != nil || !live {
		return err
	}
	_, err = m.emit(m.hooks.OnToggle, value)
	return err
}

func (m *ChoiceMember) Select() (completed bool, err error) {
	result, err := m.activateChoice(0)
	return result.Completed, err
}

func (m *ChoiceMember) ActivateAcceptedUI() (completed bool, err error) {
	result, err := m.activateChoice(2)
	return result.Completed, err
}

type ChoiceActivation struct {
	Completed   bool
	ExecuteTail bool
}

func (m *ChoiceMember) ActivateAccepted(flags uint32) (ChoiceActivation, error) {
	return m.activateChoice(flags)
}

func (m *ChoiceMember) activateChoice(flags uint32) (ChoiceActivation, error) {
	live, err := m.current()
	if err != nil || !live {
		return ChoiceActivation{}, err
	}
	if m.group == nil {
		return ChoiceActivation{}, errors.New("choice activation requires a group")
	}
	if m.Selected() {

		_, err := m.project(false)
		return ChoiceActivation{}, err
	}

	if m.suppressed {
		return ChoiceActivation{ExecuteTail: true}, nil
	}
	requested, group := m.choice, m.group
	m.suppressed = true
	defer func() { m.suppressed = false }()
	err = group.SetValue(requested)
	m.suppressed = false
	if err != nil {
		return ChoiceActivation{}, err
	}

	live, err = m.project(false)
	if err != nil || !live {
		return ChoiceActivation{}, err
	}

	if flags&1 == 0 {
		if flags&2 != 0 {
			live, err = m.emit(m.hooks.OnUIToggle, requested)
			if err != nil || !live {
				return ChoiceActivation{}, err
			}
		}
		live, err = m.emit(m.hooks.OnToggle, requested)
		if err != nil || !live {
			return ChoiceActivation{}, err
		}
	}
	return ChoiceActivation{Completed: true, ExecuteTail: true}, nil
}
