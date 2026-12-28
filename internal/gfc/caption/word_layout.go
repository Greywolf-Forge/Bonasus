package caption

import "fmt"

type WordFontMetrics struct{ Height, Baseline int32 }
type WordUnitMetrics struct{ Advance, Height int32 }
type WordRange struct{ Start, End int32 }

type WordLayoutContext struct {
	Font  WordFontMetrics
	Range WordRange
}

type WordUnitKind uint8

const (
	WordGlyph WordUnitKind = 1
	WordSpace WordUnitKind = 2
	WordTab   WordUnitKind = 3
	WordImage WordUnitKind = 4
	WordLF    WordUnitKind = 5
	WordEOF   WordUnitKind = 6
)

type WordLayoutSource interface {
	RawIndex() int32
	HeaderRange() WordRange
	ResolveStyle() (WordFontMetrics, error)
	UnitKind() (WordUnitKind, error)
	MeasureUnit(kind WordUnitKind, originX int32) (WordUnitMetrics, error)
	CurrentImage() any
	Move(delta int32) error
}

type WordPhysicalRun struct {
	Flags                      uint32
	Origin, Size               [2]int32
	Baseline                   int32
	SourceOffset, SourceLength int32
	Image                      any
}
type WordLine struct {
	SourceOffset            int32
	Width, Height, Baseline int32
	TerminalFlags           uint32
	Runs                    []WordPhysicalRun
}
type WordPlan struct {
	SourceStart int32
	Size        [2]int32
	Lines       []WordLine
	EndContext  WordLayoutContext
}

type wordCurrentRun struct {
	origin                [2]int32
	width, height         int32
	baseline, sourceStart int32
}
type wordCheckpoint struct {
	raw          int32
	run          wordCurrentRun
	emittedCount int
}
type wordUnitResult struct {
	flags  uint32
	kind   WordUnitKind
	width  int32
	height int32
	step   int32
}

func wordRefresh(source WordLayoutSource, context *WordLayoutContext) error {
	font, err := source.ResolveStyle()
	if err != nil {
		return err
	}
	context.Font = font
	context.Range = source.HeaderRange()
	return nil
}

func wordRewind(source WordLayoutSource, context *WordLayoutContext, paragraphStart int32,
	line *WordLine, current *wordCurrentRun, checkpoint wordCheckpoint, unit *wordUnitResult) error {
	unit.flags |= 0x1040
	if len(line.Runs) <= checkpoint.emittedCount {
		current.origin = checkpoint.run.origin
		current.width = checkpoint.run.width
		current.height = checkpoint.run.height
		current.baseline = checkpoint.run.baseline

		unit.flags |= 0x10
	} else {
		line.Runs = line.Runs[:checkpoint.emittedCount+1]
		last := &line.Runs[len(line.Runs)-1]
		last.Size[0] = checkpoint.run.width
		last.Size[1] = checkpoint.run.height
		last.SourceLength = checkpoint.raw - (paragraphStart + line.SourceOffset + last.SourceOffset) + 1
		last.Flags |= 0x10
		unit.flags &^= 0x10
	}
	if err := source.Move(checkpoint.raw - source.RawIndex()); err != nil {
		return err
	}

	if source.RawIndex() < context.Range.Start {
		return wordRefresh(source, context)
	}
	return nil
}

func wordEmit(source WordLayoutSource, context WordLayoutContext, paragraphStart int32,
	line *WordLine, current wordCurrentRun, unit wordUnitResult) {
	if current.height == 0 {
		current.height = context.Font.Height
	}
	run := WordPhysicalRun{
		Origin: current.origin, Size: [2]int32{current.width, current.height}, Baseline: current.baseline,
		SourceOffset: current.sourceStart - (paragraphStart + line.SourceOffset),
	}
	switch unit.kind {
	case WordImage:
		run.Flags, run.SourceLength, run.Image = 1, 1, source.CurrentImage()
	case WordTab:
		run.Flags, run.SourceLength = 2, 1
	default:
		run.SourceLength = source.RawIndex() - current.sourceStart
	}

	if unit.flags&0x40 != 0 {
		run.Flags |= 0x10
	}
	line.Runs = append(line.Runs, run)
}

func wordFinishLine(line *WordLine) {

	for _, run := range line.Runs {
		line.Width += run.Size[0]
		line.Height = max(line.Height, run.Origin[1]+run.Size[1])
		line.Baseline = max(line.Baseline, run.Baseline)
	}
	for i := range line.Runs {
		run := &line.Runs[i]
		run.Origin[1] = line.Baseline - run.Baseline
		line.Height = max(line.Height, run.Origin[1]+run.Size[1])
	}
}

func WordLayout(source WordLayoutSource, initial WordLayoutContext, availableWidth int32) (plan WordPlan, err error) {
	if source == nil {
		return plan, fmt.Errorf("WORD layout requires an admitted source iterator")
	}
	context := initial
	defer func() { plan.EndContext = context }()
	plan.SourceStart = source.RawIndex()
	var lineOffset int32
	for {
		line := WordLine{SourceOffset: lineOffset, Baseline: context.Font.Baseline}
		checkpoint := wordCheckpoint{raw: -1}
		var terminal uint32
		for {
			current := wordCurrentRun{
				height: context.Font.Height, baseline: context.Font.Baseline, sourceStart: source.RawIndex(),
			}
			if len(line.Runs) != 0 {
				last := line.Runs[len(line.Runs)-1]
				current.origin = [2]int32{last.Origin[0] + last.Size[0], last.Origin[1]}
			}
			var unit wordUnitResult
			for {
				unit = wordUnitResult{flags: 1, step: 1}
				flush := false
				if source.RawIndex() > context.Range.End {
					header := source.HeaderRange()
					if header.Start != header.End+1 {
						if err = wordRefresh(source, &context); err != nil {
							return plan, err
						}
						if current.width > 0 {
							unit.flags, unit.step, flush = 0x10, 0, true
						} else {

							current.baseline = context.Font.Baseline
						}
					}
				}
				if !flush {
					unit.kind, err = source.UnitKind()
					if err != nil {
						return plan, err
					}
					switch unit.kind {
					case WordEOF:
						unit.flags |= 0x11010
					case WordLF:
						unit.flags |= 0x1010
						unit.height = context.Font.Height

						current.height = max(current.height, unit.height)
					case WordGlyph, WordSpace, WordTab, WordImage:
						if (unit.kind == WordTab || unit.kind == WordImage) && current.width > 0 {

							unit.flags, unit.step, unit.kind = 0x10, 0, 0
							flush = true
							break
						}
						metric, measureErr := source.MeasureUnit(unit.kind, current.origin[0])
						if measureErr != nil {
							return plan, measureErr
						}
						unit.width, unit.height = metric.Advance, context.Font.Height
						switch unit.kind {
						case WordSpace:
							unit.flags |= 0x2
						case WordTab:
							unit.flags |= 0x12
						case WordImage:
							unit.flags |= 0x12
							unit.height = metric.Height
							current.baseline = max(current.baseline, unit.height)
						}
						accepted := true
						if current.origin[0]+current.width+unit.width > availableWidth {
							switch {
							case checkpoint.raw > 0:
								if err = wordRewind(source, &context, plan.SourceStart, &line, &current, checkpoint, &unit); err != nil {
									return plan, err
								}
								accepted = false
							case unit.kind == WordSpace:

							default:
								unit.flags |= 0x1050
								if len(line.Runs) != 0 || current.width != 0 {
									unit.flags &^= 1
								}
								accepted = false
							}
						}
						if accepted {
							current.width += unit.width
							current.height = max(current.height, unit.height)
						}
					default:
						return plan, fmt.Errorf("WORD source returned unadmitted unit kind %d", unit.kind)
					}
				}

				if unit.flags&0x2 != 0 {
					checkpoint = wordCheckpoint{raw: source.RawIndex(), run: current, emittedCount: len(line.Runs)}
				}
				if unit.flags&1 != 0 {
					if err = source.Move(unit.step); err != nil {
						return plan, err
					}
				}
				if unit.flags&0x10 != 0 {
					wordEmit(source, context, plan.SourceStart, &line, current, unit)
					break
				}
				if unit.flags&0x11000 != 0 {
					break
				}
			}
			terminal = unit.flags
			if terminal&0x1000 != 0 {
				break
			}
		}
		line.TerminalFlags = terminal
		wordFinishLine(&line)
		plan.Lines = append(plan.Lines, line)
		plan.Size[0] = max(plan.Size[0], line.Width)
		plan.Size[1] += line.Height
		if terminal&0x10000 != 0 {
			return plan, nil
		}

		last := line.Runs[len(line.Runs)-1]
		lineOffset = line.SourceOffset + last.SourceOffset + last.SourceLength
	}
}
