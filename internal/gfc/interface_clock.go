package gfc

type InterfaceClock struct{ last uint32 }

func (c *InterfaceClock) Quarter(now func() uint32, run func() error) error {
	if now()-c.last < 250 {
		return nil
	}
	if err := run(); err != nil {
		return err
	}
	c.last = now()
	return nil
}

func (o *Owner) VisitForcedScreens(visit func(int32) error) error {
	return o.visitScreens(func(s *Screen) error {
		if !s.ForcedRedraw {
			return nil
		}
		return visit(s.ID)
	})
}
