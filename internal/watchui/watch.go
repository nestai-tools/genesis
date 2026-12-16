package watchui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/nestai-tools/genesis/analysis"
)

type Reader func(context.Context) (analysis.WorkspaceStatus, bool, error)

type Options struct {
	Read     Reader
	Interval time.Duration
	Auto     bool
	Provider string
	Generate analysis.Generate
}

type layoutResult struct {
	msg Message
	err error
	seq int
}

func (o Options) layout(ctx context.Context, data Data, w, h, seq int) layoutResult {
	if o.Generate == nil {
		return layoutResult{err: errors.New("no layout provider"), seq: seq}
	}
	m, err := Compose(ctx, o.Generate, data, w, h)
	return layoutResult{m, err, seq}
}

// Stream uses the same catalog, messages and validation as the interactive
// view. The optional model can be slow, so keep publishing data while it runs.
func (o Options) Stream(ctx context.Context, out, diagnostics io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var surface Surface
	enc := json.NewEncoder(out)
	reply := make(chan layoutResult, 1)
	tick := time.NewTicker(o.Interval)
	defer tick.Stop()
	for {
		s, changed, err := o.Read(ctx)
		if err != nil {
			return err
		}
		if changed {
			msg := surface.Snapshot(s, time.Now())
			if err := surface.Apply(msg); err != nil {
				return err
			}
			if err := enc.Encode(msg); err != nil {
				return err
			}
			if msg.Create != nil && o.Auto {
				go func(d Data) { reply <- o.layout(ctx, d, 80, 24, 0) }(surface.Data)
			}
		}
		select {
		case <-ctx.Done():
			return enc.Encode(Close())
		case r := <-reply:
			if r.err != nil || surface.Apply(r.msg) != nil {
				fmt.Fprintln(diagnostics, "AI layout unavailable. Keeping the local layout.")
			} else if err := enc.Encode(r.msg); err != nil {
				return err
			}
		case <-tick.C:
		}
	}
}

type snapshot struct {
	state   analysis.WorkspaceStatus
	changed bool
	err     error
}
type model struct {
	opts             Options
	ctx              context.Context
	surface          Surface
	width, height    int
	selected, offset int
	detail, ai, busy bool
	batchView        bool
	colorTiles       bool
	seq              int
	cancel           context.CancelFunc
	note             string
	err              error
	now              time.Time
}

func (o Options) Run(ctx context.Context, out io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := &model{opts: o, ctx: ctx, width: 80, height: 24, now: time.Now()}
	program := tea.NewProgram(m, tea.WithContext(ctx), tea.WithOutput(out), tea.WithoutSignalHandler())
	if _, err := program.Run(); err != nil {
		return err
	}
	return m.err
}

func (m *model) read() tea.Msg {
	s, changed, err := m.opts.Read(m.ctx)
	return snapshot{s, changed, err}
}

type clockTick struct{}

const blinkInterval = 500 * time.Millisecond

func tickClock() tea.Cmd {
	return tea.Tick(blinkInterval, func(time.Time) tea.Msg { return clockTick{} })
}
func (m *model) Init() tea.Cmd { return tea.Batch(m.read, tickClock()) }

func (m *model) compose() tea.Cmd {
	if m.busy || m.surface.Root.ID == "" {
		return nil
	}
	m.busy = true
	m.note = ""
	m.seq++
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	data, w, h, seq := m.surface.Data, m.width, m.height, m.seq
	return func() tea.Msg {
		defer cancel()
		return m.opts.layout(ctx, data, w, h, seq)
	}
}

type poll struct{}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.ColorProfileMsg:
		m.colorTiles = v.Profile >= colorprofile.ANSI
	case clockTick:
		m.now = time.Now()
		return m, tickClock()
	case tea.WindowSizeMsg:
		if v.Width > 0 && v.Height > 0 {
			m.width, m.height = v.Width, v.Height
		}
	case snapshot:
		if v.err != nil {
			m.err = v.err
			return m, tea.Quit
		}
		m.now = time.Now()
		var ask tea.Cmd
		if v.changed {
			event := m.surface.Snapshot(v.state, m.now)
			if err := m.surface.Apply(event); err != nil {
				m.err = err
				return m, tea.Quit
			}
			m.selected = min(m.selected, max(0, len(v.state.Documents)-1))
			if event.Create != nil && m.opts.Auto {
				ask = m.compose()
			}
		}
		return m, tea.Batch(ask, tea.Tick(m.opts.Interval, func(time.Time) tea.Msg { return poll{} }))
	case poll:
		return m, m.read
	case layoutResult:
		if v.seq != m.seq {
			return m, nil
		}
		m.busy = false
		if v.err != nil || m.surface.Apply(v.msg) != nil {
			m.note = "AI layout unavailable · view unchanged"
		} else {
			m.ai = true
			m.offset = 0
		}
	case tea.KeyPressMsg:
		docs := len(m.surface.Data.State.Documents)
		hasDocs := docs > 0 && slices.Contains(m.surface.Root.Children, "documents")
		switch v.String() {
		case "b":
			m.batchView = !m.batchView
			m.offset = 0
		case "ctrl+c", "q", "esc":
			return m, tea.Quit
		case "a":
			return m, m.compose()
		case "l":
			if m.cancel != nil {
				m.cancel()
			}
			m.seq++
			m.busy, m.ai, m.note, m.offset = false, false, "", 0
			if m.surface.Root.ID != "" {
				m.err = m.surface.Apply(Local())
			}
		case "up", "k":
			if hasDocs {
				m.selected = max(0, m.selected-1)
			}
		case "down", "j":
			if hasDocs {
				m.selected = min(docs-1, m.selected+1)
			}
		case "enter":
			if hasDocs {
				m.detail = !m.detail
			}
		case "pgdown", "ctrl+f":
			m.scroll(max(1, m.height-6))
		case "pgup", "ctrl+b":
			m.scroll(-max(1, m.height-6))
		case "home":
			m.offset = 0
		case "end":
			m.scroll(1 << 20)
		}
	}
	return m, nil
}
