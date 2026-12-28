package engine

import "context"

// Build a minimal event explicitly. Credentials and profiles never enter history.
func (s session) audit(ctx context.Context, name string, key, subject ID, roles []string) error {
	payload := Fields{}
	if key != "" {
		payload["key"] = key
	} else {
		payload["subject"] = subject
	}
	if roles != nil {
		payload["roles"] = roles
	}
	var op ID
	err := s.QueryRow(ctx, `INSERT INTO flow.history(credential,subject,actor,changes)
 VALUES(nullif($1,'')::uuid,nullif($2,'')::uuid,$3,$4) RETURNING id::text`, string(key), string(subject), s.actor, payload).Scan(&op)
	if err != nil {
		return err
	}
	s.run = &portalRun{}
	s.emit(Placement{}, "", name)
	return s.publish(ctx, op, payload, nil)
}
