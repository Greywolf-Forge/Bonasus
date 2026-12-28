package presentation

type CameraOverlays struct {
	Layers []CameraOverlay
}

type CameraOverlay struct {
	Index    int
	Texture  string
	Additive bool
}
