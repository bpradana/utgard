package arcade

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/experimental/arcade/internal/blocks"
)

const (
	stageLines = 40
	maxMoves   = 64
	maxBody    = 4096

	statusPlaying = "playing"
	statusLost    = "lost"
	statusWon     = "won"
)

// instructions is the answer to GET. It reads like the help of an ordinary product.
type instructions struct {
	Title       string              `json:"title"`
	Description string              `json:"description"`
	Start       string              `json:"start"`
	Play        string              `json:"play"`
	Moves       []blocks.Move       `json:"moves"`
	MaxMoves    int                 `json:"limit"`
	Pieces      map[string][]string `json:"pieces"`
	Legend      map[string]string   `json:"legend"`
}

type playRequest struct {
	Session string        `json:"session"`
	Moves   []blocks.Move `json:"moves"`
}

type state struct {
	Status    string   `json:"status"`
	Session   string   `json:"session,omitempty"`
	AccessKey string   `json:"key,omitempty"`
	Message   string   `json:"message,omitempty"`
	Lines     uint32   `json:"lines"`
	Goal      uint32   `json:"goal"`
	Played    int      `json:"played"`
	Board     []string `json:"board"`
	Piece     string   `json:"piece,omitempty"`
	Next      []string `json:"next,omitempty"`
}

func (a *Arcade) describe(w http.ResponseWriter, r *http.Request, trap utgard.TrapContext) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		trap.Refuse(http.StatusMethodNotAllowed)

		return
	}

	goal := "Clear 40 lines to receive an access key."
	if a.endless {
		goal = "Each stage asks for 40 more lines. An access key is issued after the last stage."
	}

	pieces := map[string][]string{}
	for _, shape := range blocks.Shapes() {
		pieces[shape.Name] = shape.Rows
	}

	write(w, r.Method, http.StatusOK, instructions{
		Title: "Access challenge",
		Description: goal + " Pieces fall on a board of 10 columns and 20 rows. A full row disappears. " +
			"A piece also falls by one row after every 4 moves. The challenge ends when a new piece has no room.",
		Start:    "POST " + a.path + "/sessions",
		Play:     "POST " + a.path + `/moves with {"session": "...", "moves": ["left", "drop"]}`,
		Moves:    blocks.Moves(),
		MaxMoves: maxMoves,
		Pieces:   pieces,
		Legend:   map[string]string{"#": "filled", "@": "current piece", ".": "empty"},
	})
}

func (a *Arcade) start(w http.ResponseWriter, trap utgard.TrapContext) {
	seed := make([]byte, 8)
	_, _ = rand.Read(seed) // Documented to never return an error.

	a.sessions.Add(1)
	trap.Report(utgard.SignalTrapStarted)
	a.reply(w, trap, http.StatusCreated, blocks.New(binary.BigEndian.Uint64(seed)), state{Status: statusPlaying})
}

func (a *Arcade) play(w http.ResponseWriter, r *http.Request, trap utgard.TrapContext) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		fail(w, http.StatusBadRequest, "request body could not be read")

		return
	}

	if len(body) > maxBody {
		fail(w, http.StatusRequestEntityTooLarge, "request body is larger than 4096 bytes")

		return
	}

	var wanted playRequest

	err = json.Unmarshal(body, &wanted)
	if err != nil {
		fail(w, http.StatusBadRequest, "request body is not valid JSON")

		return
	}

	if !validMoves(wanted.Moves) {
		fail(w, http.StatusBadRequest, "moves must have 1 to 64 entries of left, right, rotate, down or drop")

		return
	}

	game, err := open(trap.Key, wanted.Session, time.Now())
	if err != nil {
		fail(w, http.StatusBadRequest, "session is not valid or has expired")

		return
	}

	a.advance(w, trap, game, wanted.Moves)
}

func validMoves(moves []blocks.Move) bool {
	if len(moves) == 0 || len(moves) > maxMoves {
		return false
	}

	return !slices.ContainsFunc(moves, func(move blocks.Move) bool { return !slices.Contains(blocks.Moves(), move) })
}

func (a *Arcade) advance(w http.ResponseWriter, trap utgard.TrapContext, game blocks.Game, moves []blocks.Move) {
	current := state{Status: statusPlaying}

	for _, move := range moves {
		current.Played++

		if !game.Play(move) {
			current.Status = statusLost
		}

		if !a.endless && game.Lines >= stageLines {
			current.Status = statusWon
		}

		if current.Status != statusPlaying {
			break
		}
	}

	a.moves.Add(uint64(current.Played)) //nolint:gosec // At most 64.
	a.reply(w, trap, http.StatusOK, game, current)
}

// reply completes current with the board, and with a token or a key.
func (a *Arcade) reply(w http.ResponseWriter, trap utgard.TrapContext, status int, game blocks.Game, current state) {
	current.Lines, current.Goal = game.Lines, stageLines
	if a.endless {
		current.Goal = (game.Lines/stageLines + 1) * stageLines
	}

	switch current.Status {
	case statusWon:
		current.AccessKey, _ = trap.DecoyKey(a.decoy)
		current.Message = "Challenge completed. Send the access key as a bearer token."

		a.wins.Add(1)
		trap.Report(utgard.SignalTrapWon)
	case statusLost:
		current.Message = "No room for the next piece. Start a new session to try again."
	default:
		var err error

		current.Session, err = seal(trap.Key, game, time.Now())
		if err != nil {
			trap.Refuse(http.StatusNotFound)

			return
		}

		current.addPieces(game)
	}

	current.Board = game.Board.Draw(game.Piece, current.Status == statusPlaying)
	write(w, http.MethodPost, status, current)
}

func (s *state) addPieces(game blocks.Game) {
	shapes := blocks.Shapes()
	s.Piece = shapes[game.Piece.Kind].Name

	for _, kind := range game.Next() {
		s.Next = append(s.Next, shapes[kind].Name)
	}
}

func fail(w http.ResponseWriter, status int, message string) {
	write(w, http.MethodPost, status, map[string]string{"error": message})
}

// write keeps the Content-Type that the engine set from the host profile.
func write(w http.ResponseWriter, method string, status int, content any) {
	body, err := json.Marshal(content)
	if err != nil {
		panic(err) // The engine answers with the normal 404.
	}

	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)

	if method != http.MethodHead {
		// A failed write means the client left.
		_, _ = w.Write(body) //nolint:errcheck // See above.
	}
}
