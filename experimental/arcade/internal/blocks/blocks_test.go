package blocks_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/bpradana/utgard/experimental/arcade/internal/blocks"
)

func play(t *testing.T, game *blocks.Game, moves ...blocks.Move) {
	t.Helper()

	for _, move := range moves {
		if !game.Play(move) {
			t.Fatal("the game ended")
		}
	}
}

func TestSameSeedAndMovesGiveTheSameBoard(t *testing.T) {
	t.Parallel()

	first, second, other := blocks.New(7), blocks.New(7), blocks.New(8)
	moves := []blocks.Move{blocks.Left, blocks.Rotate, blocks.Drop, blocks.Right, blocks.Down, blocks.Drop}

	play(t, &first, moves...)
	play(t, &second, moves...)
	play(t, &other, moves...)

	if first != second || first.Board == other.Board {
		t.Errorf("%+v\n%+v\n%+v", first, second, other)
	}
}

// This order is part of every open session, so it must not change with a Go version.
func TestPieceOrderIsFixed(t *testing.T) {
	t.Parallel()

	game := blocks.New(1)
	got := append([]uint8{game.Piece.Kind}, game.Next()...)

	if want := []uint8{0, 5, 1, 4, 2, 6}; !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}

func TestEveryGroupHasEveryKind(t *testing.T) {
	t.Parallel()

	for seed := range uint64(200) {
		game := blocks.New(seed)
		kinds := append([]uint8{game.Piece.Kind}, game.Next()...)
		slices.Sort(kinds)

		if len(slices.Compact(kinds)) != len(kinds) {
			t.Fatalf("seed %d repeats a kind in the first group", seed)
		}
	}
}

func TestFullRowsDisappear(t *testing.T) {
	t.Parallel()

	var board blocks.Board

	board[17] = 0b0000000010
	board[18] = 0b1111111110
	board[19] = 0b1111111110

	// An upright bar in the left column fills the two lowest rows.
	bar := blocks.Spawn(0)
	board.Apply(&bar, blocks.Rotate)

	for range 6 {
		board.Apply(&bar, blocks.Left)
	}

	board.Apply(&bar, blocks.Drop)

	if lines := board.Land(bar); lines != 2 {
		t.Fatalf("%d rows removed", lines)
	}

	if board[19] != 0b11 || board[18] != 0b1 || board[17] != 0 {
		t.Errorf("rows %b %b %b", board[17], board[18], board[19])
	}
}

func TestPiecesStayInside(t *testing.T) {
	t.Parallel()

	for kind := range blocks.Shapes() {
		checkEdge(t, uint8(kind), blocks.Left)
		checkEdge(t, uint8(kind), blocks.Right)
	}
}

func checkEdge(t *testing.T, kind uint8, side blocks.Move) {
	t.Helper()

	var board blocks.Board

	piece := blocks.Spawn(kind)
	for range 15 {
		board.Apply(&piece, side)
		board.Apply(&piece, blocks.Rotate)
	}

	if !board.Fits(piece) || strings.Count(strings.Join(board.Draw(piece, true), ""), "@") != 4 {
		t.Errorf("kind %d left the board: %+v", kind, piece)
	}
}

// Without this rule, a player could move one piece forever.
func TestPiecesFallWithEveryFourthMove(t *testing.T) {
	t.Parallel()

	game := blocks.New(3)
	play(t, &game, blocks.Left, blocks.Right, blocks.Left)

	if game.Piece.Y != 0 {
		t.Errorf("row %d after 3 moves", game.Piece.Y)
	}

	play(t, &game, blocks.Right)

	if game.Piece.Y != 1 {
		t.Errorf("row %d after 4 moves", game.Piece.Y)
	}

	play(t, &game, slices.Repeat([]blocks.Move{blocks.Left}, 80)...)

	if game.Number != 1 {
		t.Errorf("%d pieces landed", game.Number)
	}
}

func TestStackedPiecesEndTheGame(t *testing.T) {
	t.Parallel()

	game := blocks.New(5)

	for range 30 {
		if !game.Play(blocks.Drop) {
			return
		}
	}

	t.Error("30 pieces in the middle did not end the game")
}
