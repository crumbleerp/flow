package engine

import "encoding/json"

// Review is the current group for one visit to a portal stage.
type Review struct {
	ID        ID                `json:"id"`
	Wait      string            `json:"wait"`
	Waiting   bool              `json:"waiting"`
	Completed bool              `json:"completed"`
	Branches  map[string]Branch `json:"branches"`
}

type Branch struct {
	Placement ID     `json:"placement"`
	Outcome   string `json:"outcome,omitempty"`
	Reused    bool   `json:"reused"`
}

// Read the visit alongside placement data so list and get share one snapshot.
const reviewSQL = `(SELECT jsonb_build_object(
 'id',v.id,'completed',v.completed IS NOT NULL,
 'branches',(SELECT jsonb_object_agg(b.board,jsonb_build_object(
 'placement',b.child,'outcome',b.outcome,'reused',b.reused))
 FROM flow.branches b WHERE b.visit=v.id))
 FROM flow.visits v WHERE v.parent=p.id AND v.departed IS NULL)`

func (s session) reviews(raw []byte, rec *Record) error {
	if err := json.Unmarshal(raw, &rec.Placements); err != nil {
		return err
	}
	for _, p := range rec.Placements {
		if p.Review == nil {
			continue
		}
		g := stage(s.def.Boards[p.Board], p.Stage).Portals
		if g == nil {
			return ErrState
		}
		p.Review.Wait = g.Wait
		if g.Wait == "" {
			p.Review.Wait = "all"
		}
		p.Review.Waiting = !p.Review.Completed && p.Review.Wait != "none"
	}
	return nil
}

const placementSQL = `jsonb_build_object('id',p.id,'board',p.board,'stage',p.stage,
 'position',p.position::text,'review',` + reviewSQL + `)`
