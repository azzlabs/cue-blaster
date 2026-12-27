// Package dsp contains pure audio processing blocks: no I/O, no
// allocations in the methods called by the audio thread.
package dsp

import "math"

// MinDB is the level below which a gain is considered silence (−∞).
const MinDB = -120.0

// DBToLinear converts decibels into a linear gain. Values <= MinDB are 0.
func DBToLinear(db float64) float64 {
	if db <= MinDB {
		return 0
	}
	return math.Pow(10, db/20)
}

// LinearToDB converts a linear gain into decibels. 0 returns MinDB.
func LinearToDB(g float64) float64 {
	if g <= 0 {
		return MinDB
	}
	db := 20 * math.Log10(g)
	if db < MinDB {
		return MinDB
	}
	return db
}

// Ramp moves a gain linearly toward a target, one step per frame,
// to avoid clicks and "zipper noise" when a volume changes.
type Ramp struct {
	current float64
	target  float64
	step    float64
	left    int
}

// NewRamp creates a ramp resting on the given value.
func NewRamp(value float64) Ramp {
	return Ramp{current: value, target: value}
}

// Set sets a new target to reach in frames frames (0 = immediately).
func (r *Ramp) Set(target float64, frames int) {
	r.target = target
	if frames <= 0 {
		r.current = target
		r.left = 0
		r.step = 0
		return
	}
	r.left = frames
	r.step = (target - r.current) / float64(frames)
}

// Next returns the gain for the current frame and advances by one frame.
func (r *Ramp) Next() float64 {
	if r.left > 0 {
		r.current += r.step
		r.left--
		if r.left == 0 {
			r.current = r.target
		}
	}
	return r.current
}

// Value returns the current gain without advancing.
func (r *Ramp) Value() float64 { return r.current }

// Target returns the ramp's target.
func (r *Ramp) Target() float64 { return r.target }

// Remaining returns the frames left to the target.
func (r *Ramp) Remaining() int { return r.left }

// Done reports whether the ramp has reached its target.
func (r *Ramp) Done() bool { return r.left == 0 }
