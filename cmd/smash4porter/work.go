package main

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"
	"time"

	. "modernc.org/tk9.0"
)

//go:embed icons/96.png
var icon96 []byte

// task is something slow that runs beside the window.
type task struct {
	title, step string
	done        float64 // below 0 when there is no telling
	since       time.Time
}

// belt covers the previews while tasks run.
type belt struct {
	c     *CanvasWidget
	icon  *Img
	w, h  float64
	on    bool
	drawn time.Time
}

const quick = 120 * time.Millisecond // tasks shorter than this don't show

func (a *app) work(title string, run func(step func(string, float64)), done func()) {
	t := &task{title: title, done: -1, since: time.Now()}
	a.tasks = append(a.tasks, t)
	go func() {
		run(func(s string, part float64) {
			onUI(func() { t.step, t.done = s, part })
		})
		onUI(func() {
			for i, x := range a.tasks {
				if x == t {
					a.tasks = append(a.tasks[:i], a.tasks[i+1:]...)
					break
				}
			}
			done()
		})
	}()
}

func (b *belt) init(body *TFrameWidget) {
	b.c = body.Canvas(Width(1), Height(1), Background("#2b2e33"), Highlightthickness(0))
	b.icon = NewPhoto(Data(icon96))
	Bind(b.c, "<Configure>", Command(func(e *Event) {
		w, _ := strconv.Atoi(e.Width)
		h, _ := strconv.Atoi(e.Height)
		b.w, b.h = float64(w), float64(h)
	}))
}

func (a *app) showWork() {
	b := &a.belt
	var t *task
	for _, x := range a.tasks {
		if time.Since(x.since) > quick {
			t = x
		}
	}
	if t == nil {
		if b.on {
			b.on = false
			GridRemove(b.c.Window)
			App.WmTitle(title)
		}
		return
	}
	if !b.on {
		b.on = true
		Grid(b.c, Row(1), Column(2), Columnspan(2), Sticky("news"))
		b.c.Raise(nil)
	}
	if time.Since(b.drawn) < 30*time.Millisecond || b.w < 50 {
		return
	}
	b.drawn = time.Now()
	head := t.title
	if t.done >= 0 {
		head = fmt.Sprintf("%d%% %s", int(t.done*100), t.title)
	}
	App.WmTitle(head + " - " + title)
	b.draw(t)
}

func (b *belt) draw(t *task) {
	const box, gap, size = 112.0, 150.0, 96.0
	c := b.c
	c.Delete("all")
	now := time.Since(t.since).Seconds()
	half := min(280, b.w/2-20)
	x0, x1, y := b.w/2-half, b.w/2+half, b.h/2-20

	c.CreateRectangle(x0+20, y, x1-20, y+16, Fill("#15171a"), Width(0))
	move := now * 90
	for x := x0 + 30 + math.Mod(move, 28); x < x1-30; x += 28 {
		c.CreateRectangle(x, y+4, x+12, y+12, Fill("#565c66"), Width(0))
	}
	for x := x0 + math.Mod(move, gap); x < x1-size; x += gap {
		c.CreateImage(x+size/2, y-size/2+8, Image(b.icon))
	}
	for i, x := range []float64{x0, x1 - box} {
		c.CreateRectangle(x, y-104, x+box, y+34, Fill([]string{"#3f5f8a", "#8a4a3f"}[i]), Outline("#15171a"), Width(4))
		c.CreateText(x+box/2, y-35, Txt([]string{"Smash 4", "Brawl"}[i]), Fill("#ffffff"), Font(HELVETICA, 14, "bold"))
	}

	c.CreateText(b.w/2, y-140, Txt(t.title), Fill("#ffffff"), Font(HELVETICA, 20, "bold"), Width(b.w-20), Justify("center"))
	const tall = 24
	by := y + 62
	c.CreateRectangle(x0, by, x1, by+tall, Fill("#15171a"), Outline("#6b717c"), Width(1))
	if t.done >= 0 {
		c.CreateRectangle(x0+2, by+2, x0+2+(2*half-4)*min(1, t.done), by+tall-1, Fill("#e3b565"), Width(0))
	} else {
		wide := half / 2
		at := (2*half - 4 - wide) * (0.5 - 0.5*math.Cos(now*2.2))
		c.CreateRectangle(x0+2+at, by+2, x0+2+at+wide, by+tall-1, Fill("#e3b565"), Width(0))
	}
	step := t.step
	if step == "" {
		step = "Please wait"
	}
	if t.done >= 0 {
		step = fmt.Sprintf("%s, %d%%", step, int(t.done*100))
	}
	c.CreateText(b.w/2, by+tall+20, Txt(step), Fill("#d6d9de"), Font(HELVETICA, 12))
}
