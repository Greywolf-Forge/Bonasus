package audio

type Device struct {
	Index           uint32
	ID, Description string
}

type Devices struct {
	Server                          string
	Cookie                          uint32
	DefaultPlayback, DefaultCapture string
	Playback, Capture               []Device
	MonitorCount                    int
}
