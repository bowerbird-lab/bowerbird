package nsapp

import (
	"embed"
	"math"
	"sync"
	"time"

	"bowerbird/pkg/gallery"

	"github.com/nsgo-dev/nsgo/audio"
	nsgocore "github.com/nsgo-dev/nsgo/core"
)

//go:embed sfx/*.wav
var shuffleSFXFS embed.FS

type shuffleSFX struct {
	mu     sync.Mutex
	loaded bool
	tick   *nsgocore.Sound
	open   *nsgocore.Sound
	whoosh *nsgocore.Sound
	win    *nsgocore.Sound
}

func newShuffleSFX(cx *nsgocore.Scope) *shuffleSFX {
	s := &shuffleSFX{}
	if cx == nil {
		return s
	}
	load := func(name string, assign func(*nsgocore.Sound)) {
		data, err := shuffleSFXFS.ReadFile("sfx/" + name)
		if err != nil || len(data) == 0 {
			return
		}
		audio.LoadSound(cx, audio.Source{Data: data}, func(snd *nsgocore.Sound, err error) {
			if err != nil || snd == nil {
				return
			}
			s.mu.Lock()
			assign(snd)
			s.mu.Unlock()
		})
	}
	load("dial_tick.wav", func(snd *nsgocore.Sound) { s.tick = snd })
	load("dial_open.wav", func(snd *nsgocore.Sound) { s.open = snd })
	load("spin_whoosh.wav", func(snd *nsgocore.Sound) { s.whoosh = snd })
	load("win_chime.wav", func(snd *nsgocore.Sound) { s.win = snd })
	s.loaded = true
	cx.Cleanup(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, snd := range []*nsgocore.Sound{s.tick, s.open, s.whoosh, s.win} {
			if snd != nil {
				snd.Close()
			}
		}
		s.tick = nil
		s.open = nil
		s.whoosh = nil
		s.win = nil
	})
	return s
}

func (s *shuffleSFX) playOpen() {
	if s == nil {
		return
	}
	s.mu.Lock()
	snd := s.open
	s.mu.Unlock()
	if snd != nil {
		snd.Play(audio.Voice{Volume: 0.42})
	}
}

func (s *shuffleSFX) playWhoosh() {
	if s == nil {
		return
	}
	s.mu.Lock()
	snd := s.whoosh
	s.mu.Unlock()
	if snd != nil {
		snd.Play(audio.Voice{Volume: 0.36})
	}
}

func (s *shuffleSFX) playWin() {
	if s == nil {
		return
	}
	s.mu.Lock()
	snd := s.win
	s.mu.Unlock()
	if snd != nil {
		snd.Play(audio.Voice{Volume: 0.48})
	}
}

func (s *shuffleSFX) playTick(rate, volume, pan float32) {
	if s == nil {
		return
	}
	s.mu.Lock()
	snd := s.tick
	s.mu.Unlock()
	if snd != nil {
		snd.Play(audio.Voice{Volume: volume, Rate: rate, Pan: pan})
	}
}

const shuffleTicksPerSecond = 14.0

func (s *shuffleSFX) scheduleSpinTicks(duration time.Duration, postUI func(func())) func() {
	if s == nil || duration <= 0 {
		return func() {}
	}
	var mu sync.Mutex
	stopped := false
	var timers []*time.Timer

	ticks := gallery.ShuffleTicks(duration, shuffleTicksPerSecond)
	for i, tk := range ticks {
		u := float64(i) / float64(max(1, len(ticks)-1))
		delay := tk.At
		rate := float32(0.86 + 0.36*tk.Speed)
		vol := float32(0.16 + 0.16*math.Sqrt(tk.Speed))
		pan := float32(math.Sin(u*math.Pi*4) * 0.25)
		idx := i
		t := time.AfterFunc(delay, func() {
			run := func() {
				mu.Lock()
				if stopped {
					mu.Unlock()
					return
				}
				mu.Unlock()
				if idx == 0 {
					s.playWhoosh()
				}
				s.playTick(rate, vol, pan)
			}
			if postUI != nil {
				postUI(run)
			} else {
				run()
			}
		})
		timers = append(timers, t)
	}

	return func() {
		mu.Lock()
		stopped = true
		list := timers
		timers = nil
		mu.Unlock()
		for _, t := range list {
			t.Stop()
		}
	}
}
