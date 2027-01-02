// Package blocks holds the rules of a falling-block puzzle. Nothing in it depends on the time, so the same seed and
// moves always give the same board.
package blocks

import (
	"crypto/sha256"
	"encoding/binary"
	"slices"
	"strings"
)

const (
	// Width is the number of columns.
	Width = 10
	// Height is the number of rows.
	Height = 20
	// Ahead is the number of pieces that a player sees in advance.
	Ahead = 5

	full         = 1<<Width - 1
	fallInterval = 4 // A piece falls by one row after this many moves that do not lower it.
	rotations    = 4
)

// Move is one action of a player.
type Move string

// The moves of a player. Drop lands the piece at once.
const (
	Left   Move = "left"
	Right  Move = "right"
	Rotate Move = "rotate"
	Down   Move = "down"
	Drop   Move = "drop"
)

// Moves returns every move.
func Moves() []Move {
	return []Move{Left, Right, Rotate, Down, Drop}
}

// Shape is a kind of piece.
type Shape struct {
	Name string
	Rows []string
	box  int // The piece rotates within a square of this size.
}

// Shapes returns the pieces. Piece.Kind is an index of it.
func Shapes() []Shape {
	return []Shape{
		{"bar", []string{"####"}, 4},
		{"square", []string{"##", "##"}, 2},
		{"tee", []string{".#.", "###"}, 3},
		{"left hook", []string{"#..", "###"}, 3},
		{"right hook", []string{"..#", "###"}, 3},
		{"left step", []string{"##.", ".##"}, 3},
		{"right step", []string{".##", "##."}, 3},
	}
}

//nolint:gochecknoglobals // Constant tables: the shapes, and the cells of every kind and rotation.
var (
	shapes  = Shapes()
	cellsOf = rotate(shapes)
)

type cell struct{ x, y int }

func rotate(shapes []Shape) [][rotations][]cell {
	table := make([][rotations][]cell, len(shapes))

	for kind, shape := range shapes {
		cells := shape.cells()

		for rotation := range rotations {
			table[kind][rotation] = slices.Clone(cells)

			for i, spot := range cells {
				cells[i] = cell{shape.box - 1 - spot.y, spot.x}
			}
		}
	}

	return table
}

func (s Shape) cells() []cell {
	var cells []cell

	for y, row := range s.Rows {
		for x, char := range row {
			if char == '#' {
				cells = append(cells, cell{x, y})
			}
		}
	}

	return cells
}

// Piece is a falling piece. X and Y are the left and top edge of its box.
type Piece struct {
	Kind, Rotation uint8
	X, Y           int8
	Ticks          uint8 // Moves since the piece last fell.
}

// Spawn returns a new piece at the top of the board.
func Spawn(kind uint8) Piece {
	return Piece{Kind: kind, X: int8((Width - shapes[kind].box) / 2)} //nolint:gosec // The centre of the board.
}

func (p Piece) cells() []cell {
	return cellsOf[p.Kind][p.Rotation]
}

// Board has one bit for each landed cell. Bit 0 is the left column and row 0 is the top.
type Board [Height]uint16

// Fits reports whether the piece is inside the board and covers no landed cell.
func (b *Board) Fits(p Piece) bool {
	for _, part := range p.cells() {
		x, y := int(p.X)+part.x, int(p.Y)+part.y
		if x < 0 || x >= Width || y >= Height || b[y]&(1<<x) != 0 {
			return false
		}
	}

	return true
}

// Apply moves the piece and reports whether it landed. An impossible move only counts as a tick.
func (b *Board) Apply(p *Piece, move Move) bool {
	switch move {
	case Drop:
		for b.fall(p) {
			continue
		}

		return true
	case Down:
		return !b.fall(p)
	case Left:
		b.shift(p, -1)
	case Right:
		b.shift(p, 1)
	case Rotate:
		b.rotate(p)
	}

	p.Ticks++

	return p.Ticks >= fallInterval && !b.fall(p)
}

// Land adds the piece to the board, removes full rows and returns their number.
func (b *Board) Land(p Piece) int {
	for _, part := range p.cells() {
		b[int(p.Y)+part.y] |= 1 << (int(p.X) + part.x)
	}

	kept := Height - 1

	for y := Height - 1; y >= 0; y-- {
		if b[y] != full {
			b[kept] = b[y]
			kept--
		}
	}

	for y := range kept + 1 {
		b[y] = 0
	}

	return kept + 1
}

// Draw returns the board as rows of text: "#" is landed, "@" is the falling piece, if it is shown, and "." is empty.
func (b *Board) Draw(p Piece, shown bool) []string {
	rows := make([]string, Height)

	for y := range rows {
		rows[y] = b.drawRow(y)
	}

	if !shown {
		return rows
	}

	for _, part := range p.cells() {
		x, y := int(p.X)+part.x, int(p.Y)+part.y
		rows[y] = rows[y][:x] + "@" + rows[y][x+1:]
	}

	return rows
}

func (b *Board) drawRow(y int) string {
	row := []byte(strings.Repeat(".", Width))

	for x := range row {
		if b[y]&(1<<x) != 0 {
			row[x] = '#'
		}
	}

	return string(row)
}

func (b *Board) fall(p *Piece) bool {
	lower := *p
	lower.Y++
	lower.Ticks = 0

	if !b.Fits(lower) {
		return false
	}

	*p = lower

	return true
}

func (b *Board) shift(p *Piece, by int8) bool {
	moved := *p
	moved.X += by

	if !b.Fits(moved) {
		return false
	}

	*p = moved

	return true
}

// rotate turns the piece to the right. Beside a wall it may move by one column.
func (b *Board) rotate(p *Piece) {
	turned := *p
	turned.Rotation = (turned.Rotation + 1) % rotations

	if b.shift(&turned, 0) || b.shift(&turned, -1) || b.shift(&turned, 1) {
		*p = turned
	}
}

// Game is the whole state. Its size is fixed.
type Game struct {
	Seed   uint64
	Board  Board
	Piece  Piece
	Number uint32 // Pieces before this one.
	Lines  uint32
}

// New starts a game.
func New(seed uint64) Game {
	return Game{Seed: seed, Piece: Spawn(kindAt(seed, 0))}
}

// Next returns the kinds of the pieces after the current one.
func (g *Game) Next() []uint8 {
	kinds := make([]uint8, Ahead)
	for i := range kinds {
		kinds[i] = kindAt(g.Seed, g.Number+1+uint32(i))
	}

	return kinds
}

// Play applies one move. It returns false when the next piece has no room, which ends the game.
func (g *Game) Play(move Move) bool {
	if !g.Board.Apply(&g.Piece, move) {
		return true
	}

	g.Lines += uint32(g.Board.Land(g.Piece)) //nolint:gosec // At most 4.
	g.Number++
	g.Piece = Spawn(kindAt(g.Seed, g.Number))

	return g.Board.Fits(g.Piece)
}

// kindAt returns the kind of a piece. Each group of 7 pieces has every kind once, so no seed is unfair. SHA-256 keeps
// the order equal on replicas with different Go versions.
func kindAt(seed uint64, number uint32) uint8 {
	order := []uint8{0, 1, 2, 3, 4, 5, 6}
	count := uint32(len(order)) //nolint:gosec // 7.

	input := binary.BigEndian.AppendUint64(nil, seed)
	hash := sha256.Sum256(binary.BigEndian.AppendUint32(input, number/count))

	for last := len(order) - 1; last > 0; last-- {
		other := int(binary.BigEndian.Uint32(hash[4*last:]) % uint32(last+1)) //nolint:gosec // Below 7.
		order[last], order[other] = order[other], order[last]
	}

	return order[number%count]
}
