package formation

import "errors"

type ColdBody struct {
	Members   []Figure
	Warmups   []float32
	Inactive  int
	Formation int
	Event     int
}

func PhysicalAlive(size, alive int, single bool) (int, error) {
	if size <= 0 || alive < 0 || alive > size {
		return 0, errors.New("invalid SDK health census")
	}
	if single && alive > 0 {
		return 1, nil
	}
	return alive, nil
}

func (c Catalog) Cold(name string, initialEvent int, current func() (int, error), p Placement, groups []int, active int, source Generator,
	draw func(int) ([]Draw, error), warmup func([]int) ([]float32, error)) (ColdBody, error) {
	n := len(groups)
	if n == 0 || active < 0 || active > n {
		return ColdBody{}, errors.New("invalid ordinary formation census")
	}
	initial, err := c.Select(name, initialEvent, n, source)
	if err != nil {
		return ColdBody{}, err
	}
	start, err := draw(n)
	if err != nil {
		return ColdBody{}, err
	}
	order := make([]int, n)
	members, err := Layout(initial, p, groups, start, make([]Figure, n), false, order)
	if err != nil {
		return ColdBody{}, err
	}
	warm, err := warmup(order)
	if err != nil {
		return ColdBody{}, err
	}

	finalEvent, err := current()
	if err != nil {
		return ColdBody{}, err
	}
	body := ColdBody{Members: members, Warmups: warm, Inactive: n - active, Formation: initial.ID, Event: finalEvent}
	notify := func(event int) error {
		if active == 0 {
			return nil
		}
		row, err := c.Select(name, event, active, source)
		if err != nil {
			return err
		}
		draws, err := draw(active)
		if err != nil {
			return err
		}
		placed, err := Layout(row, p, groups[:active], draws, body.Members[:active], true, nil)
		if err != nil {
			return err
		}
		body.Formation = row.ID
		copy(body.Members, placed)
		return nil
	}
	if active != n {

		event, err := current()
		if err != nil {
			return ColdBody{}, err
		}
		if err = notify(event); err != nil {
			return ColdBody{}, err
		}
	}
	if err = notify(finalEvent); err != nil {
		return ColdBody{}, err
	}
	return body, nil
}
