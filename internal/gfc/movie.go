package gfc

import "errors"

type MovieCause uint8

const (
	MovieEOF MovieCause = iota + 1
	MovieOnUp
)

func (o *Owner) BindInterfaceGraphic(lookup func(string) (string, error)) {
	o.interfaceGraphic = lookup
}

func (o *Owner) BindMovieCloseAction(action int32) { o.movieCloseAction = &action }

func (s *Screen) movieFallbackIndex(i int) int {
	if i > 0 && s.movieFallback != 0 && s.Widgets[i-1].allocation == s.movieFallback {
		return i - 1
	}
	return -1
}

func (s *Screen) movieRetireCount() uint64 {
	i := s.movieIndex()
	if i < 0 {
		return 0
	}
	if s.movieFallbackIndex(i) >= 0 {
		return 2
	}
	return 1
}

func (s *Screen) movieIndex() int {
	if s.movieAllocation != 0 {
		for i := range s.Widgets {
			if s.Widgets[i].allocation == s.movieAllocation {
				return i
			}
		}
	}
	return -1
}

func (s *Screen) retireMovie() {
	if i := s.movieIndex(); i >= 0 {
		fallback := s.movieFallbackIndex(i)
		s.removeBranch(i)
		if fallback >= 0 && s.activity.failure() == nil {
			s.removeBranch(fallback)
		}
		if s.activity.failure() != nil {
			return
		}
	}
	s.movieAllocation, s.movieFallback = 0, 0
}

func (o *Owner) RetireMovie(handle uint64) error {
	s, staged := o.findScreen(handle)
	if !o.active || s == nil {
		return errors.New("movie retirement outside its screen")
	}
	if s.movieAllocation != 0 {
		if err := s.activity.admit(s.movieRetireCount()); err != nil {
			return err
		}
		o.writableScreen(handle, s, staged).retireMovie()
		if err := o.activity.failure(); err != nil {
			return err
		}
		o.hierarchyDirty = true
	}
	return o.activity.failure()
}

func (o *Owner) MovieInput(input Input) (*ScreenEvent, error) {
	if !o.active {
		return nil, errors.New("movie input outside script transaction")
	}
	if input.MovieCause != MovieOnUp && input.MovieCause != MovieEOF {
		return nil, errors.New("unknown movie notification source")
	}
	current := o.view.Load()
	if !current.SameOwner(input.Frame) || !input.IsScreen() {
		return nil, ErrRetiredScreenInput
	}
	old := input.Frame.screens[input.Dialog]
	now, _ := o.findScreen(input.Dialog)
	if now == nil || !old.Active || !now.Active || old.activation != now.activation || input.Control < 0 || input.Control >= len(old.Widgets) {
		return nil, ErrRetiredScreenInput
	}
	shown := old.Widgets[input.Control]
	if shown.Kind != "BinkMovie" || shown.allocation != old.movieAllocation || shown.allocation != now.movieAllocation {
		return nil, ErrRetiredScreenInput
	}
	if input.MovieCause == MovieOnUp {
		idx := now.movieIndex()
		if idx < 0 || !sameWidgetBranch(old, now, shown, now.Widgets[idx], false) {
			return nil, ErrRetiredScreenInput
		}
	}
	if now.ID < 0 {
		return nil, nil
	}
	return &ScreenEvent{ID: now.ID, handle: now.handle, activation: now.activation}, nil
}
