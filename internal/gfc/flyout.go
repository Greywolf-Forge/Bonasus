package gfc

type FlyoutRow struct {
	Text string
	Kind FlyoutKind
}
type FlyoutKind uint8

const (
	FlyoutAction FlyoutKind = iota
	FlyoutBegin
	FlyoutEnd
)

type Flyout struct {
	Serial uint64
	X, Y   int
	Rows   []FlyoutRow
}
type FlyoutReply struct {
	Serial  uint64
	Ordinal int
	Dismiss bool
}
