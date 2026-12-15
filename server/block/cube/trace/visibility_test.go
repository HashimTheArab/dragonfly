package trace_test

import (
	"math"
	"testing"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/block/cube/trace"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

type visibilityWorld map[cube.Pos]world.Block

func (w visibilityWorld) Block(pos cube.Pos) world.Block {
	if pos.Y() < -64 || pos.Y() > 319 {
		panic("out-of-range block read")
	}
	if b, ok := w[pos]; ok {
		return b
	}
	return block.Air{}
}
func TestBlockVisibility(t *testing.T) {
	start, end := mgl64.Vec3{0.5, 0.5, 0.5}, mgl64.Vec3{3.5, 0.5, 0.5}
	wall := cube.Pos{2, 0, 0}
	for _, tt := range []struct {
		name       string
		start, end mgl64.Vec3
		blocks     visibilityWorld
		ignored    []cube.Pos
		want       trace.Visibility
	}{
		{"clear", start, end, nil, nil, trace.VisibilityClear},
		{"blocked", start, end, visibilityWorld{wall: block.Stone{}}, nil, trace.VisibilityBlocked},
		{"ignored endpoint", start, wall.Vec3Centre(), visibilityWorld{wall: block.Stone{}}, []cube.Pos{wall}, trace.VisibilityClear},
		{"other obstruction", start, end, visibilityWorld{wall: block.Stone{}}, []cube.Pos{{3, 0, 0}}, trace.VisibilityBlocked},
		{"zero length", start, start, nil, nil, trace.VisibilityClear},
		{"near zero", start, start.Add(mgl64.Vec3{1e-8, 0, 0}), nil, nil, trace.VisibilityClear},
		{"below bounds", mgl64.Vec3{0, -65, 0}, end, nil, nil, trace.VisibilityInvalid},
		{"ignored outside bounds", start, mgl64.Vec3{0, 320, 0}, nil, []cube.Pos{{0, 320, 0}}, trace.VisibilityInvalid},
		{"nonfinite", start, mgl64.Vec3{math.NaN(), 0, 0}, nil, nil, trace.VisibilityInvalid},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := trace.BlockVisibility(tt.blocks, cube.Range{-64, 319}, tt.start, tt.end, tt.ignored...); got != tt.want {
				t.Fatalf("got %v want %v", got, tt.want)
			}
		})
	}
}

func TestValidBlockSegment(t *testing.T) {
	bounds := cube.Range{-64, 319}
	inside := mgl64.Vec3{0.5, 0.5, 0.5}
	for _, test := range []struct {
		name       string
		start, end mgl64.Vec3
		want       bool
	}{
		{name: "finite segment", start: inside, end: mgl64.Vec3{3.5, 0.5, 0.5}, want: true},
		{name: "zero length", start: inside, end: inside, want: true},
		{name: "boundary cells", start: mgl64.Vec3{0, -64, 0}, end: mgl64.Vec3{0, 319.99, 0}, want: true},
		{name: "start below bounds", start: mgl64.Vec3{0, -64.01, 0}, end: inside},
		{name: "end above bounds", start: inside, end: mgl64.Vec3{0, 320, 0}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := trace.ValidBlockSegment(bounds, test.start, test.end); got != test.want {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		for axis := range 3 {
			invalid := inside
			invalid[axis] = value
			if trace.ValidBlockSegment(bounds, invalid, inside) || trace.ValidBlockSegment(bounds, inside, invalid) {
				t.Fatalf("accepted nonfinite coordinate %v on axis %d", value, axis)
			}
		}
	}
}

func TestValidBlockRay(t *testing.T) {
	bounds := cube.Range{-64, 319}
	inside := mgl64.Vec3{0.5, 0.5, 0.5}
	for _, test := range []struct {
		name       string
		start, end mgl64.Vec3
		want       bool
	}{
		{name: "inside", start: inside, end: inside.Add(mgl64.Vec3{3, 0, 0}), want: true},
		{name: "zero length", start: inside, end: inside, want: true},
		{name: "end below floor", start: mgl64.Vec3{0, -61, 0}, end: mgl64.Vec3{0, -66, 0}, want: true},
		{name: "end above ceiling", start: mgl64.Vec3{0, 318, 0}, end: mgl64.Vec3{0, 323, 0}, want: true},
		{name: "start below floor", start: mgl64.Vec3{0, -64.1, 0}, end: inside},
		{name: "start above ceiling", start: mgl64.Vec3{0, 320, 0}, end: inside},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := trace.ValidBlockRay(bounds, test.start, test.end); got != test.want {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		for axis := range 3 {
			invalid := inside
			invalid[axis] = value
			if trace.ValidBlockRay(bounds, invalid, inside) || trace.ValidBlockRay(bounds, inside, invalid) {
				t.Fatalf("accepted nonfinite coordinate %v on axis %d", value, axis)
			}
		}
	}
}

func TestWallOutline(t *testing.T) {
	wall := block.Wall{NorthConnection: block.ShortWallConnection(), SouthConnection: block.ShortWallConnection()}
	start, end := mgl64.Vec3{.5, 2, .5}, mgl64.Vec3{.5, 0, .5}
	hit, ok := trace.BlockIntercept(cube.Pos{}, nil, wall, start, end)
	if !ok || hit.Position().Y() != .8125 {
		t.Fatalf("top hit = %v, want low wall outline", hit)
	}
	if trace.BlockIntersects(cube.Pos{}, nil, wall, start, mgl64.Vec3{.5, .9, .5}) {
		t.Fatal("ray above low wall hit its collision extension")
	}
}
