package mermaid

import (
	"fmt"
	"strconv"
	"strings"
)

type seqParticipant struct {
	ID    string
	Label string
	Actor bool
	Order int
}

type seqEventKind int

const (
	seqMessage seqEventKind = iota
	seqNote
	seqBlockStart
	seqBlockElse
	seqBlockEnd
)

type seqNoteSide int

const (
	seqNoteOver seqNoteSide = iota
	seqNoteLeft
	seqNoteRight
)

type seqEvent struct {
	Kind seqEventKind
	// Message or note endpoints. For a note over A,B both are set.
	From, To string
	Text     string
	Dashed   bool
	Head     flowHead

	// Block and note presentation.
	Block  string
	NoteAt seqNoteSide
}

type sequenceDiagram struct {
	Participants []*seqParticipant
	ByID         map[string]*seqParticipant
	Events       []*seqEvent
	// AutoNumber turns on the `autonumber` directive: messages get a running
	// index in their label. Steps records the start value and step when the
	// directive writes them (`autonumber 10 5`), defaulting to 1 and 1.
	AutoNumber bool
	NumStart   int
	NumStep    int
}

func parseSequence(lines []string) (*sequenceDiagram, error) {
	s := &sequenceDiagram{ByID: map[string]*seqParticipant{}}
	var stack []string
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "participant "), strings.HasPrefix(lower, "actor "):
			actor := strings.HasPrefix(lower, "actor ")
			var rest string
			if actor {
				rest = strings.TrimSpace(line[len("actor "):])
			} else {
				rest = strings.TrimSpace(line[len("participant "):])
			}
			id, label := rest, rest
			if i := strings.Index(strings.ToLower(rest), " as "); i >= 0 {
				id = strings.TrimSpace(rest[:i])
				label = strings.TrimSpace(rest[i+4:])
			}
			if id == "" {
				return nil, fmt.Errorf("participant 缺少 ID：%q", line)
			}
			p := s.participant(id)
			p.Label, p.Actor = label, actor
		case strings.HasPrefix(lower, "autonumber"):
			s.AutoNumber, s.NumStart, s.NumStep = true, 1, 1
			for i, f := range strings.Fields(line)[1:] {
				if n, err := strconv.Atoi(f); err == nil {
					if i == 0 {
						s.NumStart = n
					} else if i == 1 {
						s.NumStep = n
					}
				}
			}
		case strings.HasPrefix(lower, "activate "),
			strings.HasPrefix(lower, "deactivate "), strings.HasPrefix(lower, "title "):
			// Presentation/state directives that don't change this layout.
			continue
		case strings.HasPrefix(lower, "loop "), strings.HasPrefix(lower, "alt "),
			strings.HasPrefix(lower, "opt "), strings.HasPrefix(lower, "par "),
			strings.HasPrefix(lower, "critical "), strings.HasPrefix(lower, "break "),
			strings.HasPrefix(lower, "rect "):
			word := firstWord(line)
			label := strings.TrimSpace(line[len(word):])
			stack = append(stack, word)
			s.Events = append(s.Events, &seqEvent{Kind: seqBlockStart, Block: word, Text: label})
		case lower == "else", strings.HasPrefix(lower, "else "), lower == "and", strings.HasPrefix(lower, "and "):
			if len(stack) == 0 {
				return nil, fmt.Errorf("else/and 没有对应的块：%q", line)
			}
			label := strings.TrimSpace(line[len(firstWord(line)):])
			s.Events = append(s.Events, &seqEvent{Kind: seqBlockElse, Text: label})
		case lower == "end":
			if len(stack) == 0 {
				return nil, fmt.Errorf("多余的 end")
			}
			stack = stack[:len(stack)-1]
			s.Events = append(s.Events, &seqEvent{Kind: seqBlockEnd})
		case strings.HasPrefix(lower, "note "):
			ev, err := s.note(line)
			if err != nil {
				return nil, err
			}
			s.Events = append(s.Events, ev)
		default:
			ev, err := s.message(line)
			if err != nil {
				return nil, err
			}
			s.Events = append(s.Events, ev)
		}
	}
	if len(stack) > 0 {
		return nil, fmt.Errorf("%s 块缺少 end", stack[len(stack)-1])
	}
	if len(s.Events) == 0 {
		return nil, fmt.Errorf("时序图里没有消息")
	}
	if len(s.Participants) == 0 {
		return nil, fmt.Errorf("时序图里没有参与者")
	}
	return s, nil
}

func (s *sequenceDiagram) participant(id string) *seqParticipant {
	if p := s.ByID[id]; p != nil {
		return p
	}
	p := &seqParticipant{ID: id, Label: id, Order: len(s.Participants)}
	s.Participants = append(s.Participants, p)
	s.ByID[id] = p
	return p
}

func (s *sequenceDiagram) message(line string) (*seqEvent, error) {
	colon := strings.Index(line, ":")
	head, text := line, ""
	if colon >= 0 {
		head, text = strings.TrimSpace(line[:colon]), strings.TrimSpace(line[colon+1:])
	}
	type arrow struct {
		token  string
		dashed bool
		head   flowHead
	}
	arrows := []arrow{
		{"-->>", true, flowArrow},
		{"--x", true, flowCross},
		{"--)", true, flowArrow},
		{"->>", false, flowArrow},
		{"-->", true, flowOpen},
		{"-x", false, flowCross},
		{"-)", false, flowArrow},
		{"->", false, flowOpen},
	}
	for _, a := range arrows {
		i := strings.Index(head, a.token)
		if i < 0 {
			continue
		}
		from := strings.TrimSpace(head[:i])
		to := strings.TrimSpace(head[i+len(a.token):])
		if from == "" || to == "" {
			return nil, fmt.Errorf("消息缺少参与者：%q", line)
		}
		s.participant(from)
		s.participant(to)
		return &seqEvent{Kind: seqMessage, From: from, To: to, Text: text, Dashed: a.dashed, Head: a.head}, nil
	}
	return nil, fmt.Errorf("无法解析时序图语句 %q", line)
}

func (s *sequenceDiagram) note(line string) (*seqEvent, error) {
	lower := strings.ToLower(line)
	colon := strings.Index(line, ":")
	if colon < 0 {
		return nil, fmt.Errorf("Note 缺少冒号：%q", line)
	}
	text := strings.TrimSpace(line[colon+1:])
	head := strings.TrimSpace(line[:colon])
	ev := &seqEvent{Kind: seqNote, Text: text}
	switch {
	case strings.HasPrefix(lower, "note over "):
		ids := strings.Split(strings.TrimSpace(head[len("note over "):]), ",")
		if len(ids) == 0 || strings.TrimSpace(ids[0]) == "" {
			return nil, fmt.Errorf("Note over 缺少参与者：%q", line)
		}
		ev.From = strings.TrimSpace(ids[0])
		ev.To = ev.From
		if len(ids) > 1 {
			ev.To = strings.TrimSpace(ids[1])
		}
		ev.NoteAt = seqNoteOver
	case strings.HasPrefix(lower, "note left of "):
		ev.From = strings.TrimSpace(head[len("note left of "):])
		ev.NoteAt = seqNoteLeft
	case strings.HasPrefix(lower, "note right of "):
		ev.From = strings.TrimSpace(head[len("note right of "):])
		ev.NoteAt = seqNoteRight
	default:
		return nil, fmt.Errorf("不支持的 Note 形式：%q", line)
	}
	s.participant(ev.From)
	if ev.To != "" {
		s.participant(ev.To)
	}
	return ev, nil
}
