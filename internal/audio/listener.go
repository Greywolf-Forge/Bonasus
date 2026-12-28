package audio

type ListenerPose struct {
	Eye, Right, Forward [3]float32
	Focus               [3]float32
	FocusObserved       bool
	Width, Height       int
	WrapX, WrapY        bool
	PlotSize            float32
}

func (o *Output) SetListener(p ListenerPose) {
	if o == nil {
		return
	}
	prior := o.pose.Load()
	if prior != nil && *prior == p {
		return
	}
	next := p
	o.pose.Store(&next)
}
