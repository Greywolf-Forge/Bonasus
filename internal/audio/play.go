package audio

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"

	"bonasusx5/internal/async"
)

type Play struct {
	Category Category
	Ordinal  int32
	ScriptID string
	Position [3]float32
}

type CommandKind uint8

const (
	PlayScript CommandKind = iota + 1
	SelectionReady
	Start2DVoice
	StopVoice
	SetMix
	PrepareMovieVoice
	FadeSoundtrack
	OpenWorldAmbience
	CloseWorldAmbience
	AmbientGate
	StartEntityVoice
	Pause2DVoice
	WorldLayerGate
	Observe2DVoice
	SetBusValue
	StartScriptVoice
	ObserveScriptVoice
	SetScriptVolume
	SetScriptPosition
	DestroyScriptVoice
	StopScriptVoice
	RetireScriptVoices
	retireWorldVoices
	setTrackGain
)

type Command struct {
	Ambient        *AmbientCamera
	AmbientAck     chan struct{}
	Movie          *MovieVoice
	Mix            Mix
	Bus            BusChange
	Handle         int32
	Volume         float32
	Kind           CommandKind
	Play           Play
	Ready          bool
	Voice          *VoiceRequest
	FadeOutSeconds float32
	FadeInSeconds  float32
	Entity         *EntityContext
}

type Output struct {
	Commands       *async.Inbox[Command]
	pose           atomic.Pointer[ListenerPose]
	pendingRemoval atomic.Bool
	done           chan struct{}
	mu             sync.Mutex
}

func NewOutput() *Output {
	return &Output{Commands: async.NewInbox[Command](), done: make(chan struct{})}
}

func (o *Output) Ready() bool {
	if o == nil || o.done == nil {
		return false
	}
	select {
	case <-o.done:
		return false
	default:
		return true
	}
}

func (o *Output) Close() {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.Ready() {
		close(o.done)
	}
}

func (o *Output) Submit(cmd Command) bool {
	if o == nil {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.Ready() {
		return false
	}
	o.Commands.Post(cmd)
	return true
}

type noVoiceReason uint8

const (
	noVoiceUnspecified noVoiceReason = iota
	noVoiceDisconnected
	noVoiceMuted
	noVoiceProbability
	noVoiceEmptyFamily
	noVoiceMissingID
	noVoicePoolFull
)

func (r noVoiceReason) label() string {
	switch r {
	case noVoiceDisconnected:
		return "output_disconnected"
	case noVoiceMuted:
		return "muted"
	case noVoiceProbability:
		return "script_probability"
	case noVoiceEmptyFamily:
		return "empty_sound_family"
	case noVoiceMissingID:
		return "missing_sound_id"
	case noVoicePoolFull:
		return "driver_pool_full"
	default:
		return "owner_no_handle"
	}
}

type startedVoice struct {
	handle     int32
	reason     noVoiceReason
	err        error
	sourceGain float32
}

func (v startedVoice) result() (int32, error) { return v.handle, v.err }

type VoiceRequest struct {
	retired      chan struct{}
	result       chan startedVoice
	observation  chan observed2D
	disconnected <-chan struct{}
	completed    atomic.Bool
}

func (v *VoiceRequest) Complete(handle int32, err error) bool {
	return v.completeStart(startedVoice{handle: handle, err: err})
}

func (v *VoiceRequest) completeStart(result startedVoice) bool {
	if !v.completed.CompareAndSwap(false, true) {
		return false
	}
	select {
	case <-v.disconnected:
		return false
	default:
	}
	select {
	case v.result <- result:
		return true
	case <-v.disconnected:
		return false
	}
}

func (o *Output) Start2D(script Play) (int32, error) {
	return o.startVoice(Start2DVoice, script, 0, nil)
}

func (o *Output) StartTracked2D(script Play) (int32, <-chan struct{}, error) {
	var level TrackLevel
	return level.Start(o, script, 0)
}

func validFade(seconds float32) bool {
	return seconds >= 0 && float64(seconds)*1e9 < math.MaxInt64
}

type TrackLevel struct {
	source, gain float32
	adjusted     bool
}

func (l *TrackLevel) Start(o *Output, script Play, fadeInSeconds float32) (int32, <-chan struct{}, error) {
	if !validFade(fadeInSeconds) {
		return 0, nil, errors.New("sound fade outside the finite audio clock range")
	}
	gain := float32(1)
	if l.adjusted {
		gain = l.gain
	}
	retired := make(chan struct{})
	result := o.requestStart(Command{Kind: Start2DVoice, Play: script, Volume: gain, FadeInSeconds: fadeInSeconds}, retired)
	if result.handle == 0 || result.err != nil {
		return result.handle, nil, result.err
	}
	l.source = result.sourceGain
	return result.handle, retired, nil
}

func (l *TrackLevel) Reselect(o *Output, handle int32) {
	l.gain, l.adjusted = l.source, true
	o.Submit(Command{Kind: setTrackGain, Handle: handle, Volume: l.gain})
}

func (o *Output) StartEntity(script Play, fadeInSeconds float32) (int32, error) {
	if err := validateEntityStart(script, fadeInSeconds); err != nil {
		return 0, err
	}
	return o.startVoice(StartEntityVoice, script, fadeInSeconds, nil)
}

func (o *Output) startVoice(kind CommandKind, script Play, fadeInSeconds float32, retired chan struct{}) (int32, error) {
	return o.startVoiceAt(kind, script, fadeInSeconds, retired, nil).result()
}
func (o *Output) startVoiceAt(kind CommandKind, script Play, fadeInSeconds float32, retired chan struct{}, context *EntityContext) startedVoice {
	var owned *EntityContext
	if context != nil {
		value := *context
		owned = &value
	}
	return o.requestStart(Command{Kind: kind, Play: script, Volume: 1, FadeInSeconds: fadeInSeconds, Entity: owned}, retired)
}

func (o *Output) requestStart(cmd Command, retired chan struct{}) startedVoice {
	if !o.Ready() {
		return startedVoice{reason: noVoiceDisconnected}
	}
	req := &VoiceRequest{result: make(chan startedVoice), disconnected: o.done, retired: retired}
	cmd.Voice = req
	if !o.Submit(cmd) {
		return startedVoice{reason: noVoiceDisconnected}
	}
	select {
	case result := <-req.result:
		return result
	case <-o.done:
		return startedVoice{reason: noVoiceDisconnected}
	}
}

var ErrOutputClosed = errors.New("audio owner closed before operation completion")

func (o *Output) StopAndWait(handle int32) error {
	if handle == 0 {
		return nil
	}
	if handle < 0 {
		return errors.New("audio stop outside the positive owner ID domain")
	}
	return o.waitForRetirement(StopVoice, handle)
}

func (o *Output) EndWorld() error {
	return o.waitForRetirement(retireWorldVoices, 0)
}

func (o *Output) waitForRetirement(kind CommandKind, handle int32) error {
	if !o.Ready() {
		return ErrOutputClosed
	}
	req := &VoiceRequest{result: make(chan startedVoice), disconnected: o.done}
	if !o.Submit(Command{Kind: kind, Handle: handle, Voice: req}) {
		return ErrOutputClosed
	}
	select {
	case result := <-req.result:
		return result.err
	case <-o.done:
		return ErrOutputClosed
	}
}

func (c *Catalog) NamedPlay(name string, pos [3]float32) (Play, bool, error) {
	cat := ScriptCategory(name)
	if cat == Infer {
		return Play{}, false, nil
	}
	id, err := c.Lookup(cat, name)
	if err != nil || id < 0 {
		return Play{}, false, err
	}
	return c.play(cat, id, pos)
}

func (c *Catalog) NumberedPlay(selector, id int32, pos [3]float32) (Play, bool, error) {
	var cat Category
	switch selector {
	case 1:
		cat = TwoD
	case 2:
		cat = ThreeD
	case 3:
		cat = Soundscape
	default:
		return Play{}, false, nil
	}
	return c.play(cat, id, pos)
}

func (c *Catalog) play(cat Category, id int32, pos [3]float32) (Play, bool, error) {
	if _, ok := c.families[cat]; !ok {
		return Play{}, false, fmt.Errorf("audio category %d not loaded", cat)
	}
	r, ok := c.Record(cat, id)
	if !ok {
		return Play{}, false, nil
	}
	v := Play{Category: cat, Ordinal: id, ScriptID: r.ScriptID}
	if cat == ThreeD {
		v.Position = pos
	}
	return v, true, nil
}
