package services

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/agopalakrishnan/teams360/backend/domain/healthcheck"
	"github.com/agopalakrishnan/teams360/backend/domain/team"
	"github.com/agopalakrishnan/teams360/backend/domain/user"
)

type sentMail struct{ to, subject, body string }

type recordingSender struct {
	sent []sentMail
	err  error
}

func (r *recordingSender) SendHTML(_ context.Context, to, subject, body string) error {
	r.sent = append(r.sent, sentMail{to, subject, body})
	return r.err
}

func (r *recordingSender) SendPasswordResetEmail(context.Context, string, string) error { return nil }

type stubUsers struct {
	user.Repository
	byID map[string]*user.User
}

func (s stubUsers) FindByID(_ context.Context, id string) (*user.User, error) {
	if u, ok := s.byID[id]; ok {
		return u, nil
	}
	return nil, errors.New("not found")
}

type stubTeams struct {
	team.Repository
	byID map[string]*team.Team
}

func (s stubTeams) FindByID(_ context.Context, id string) (*team.Team, error) {
	if t, ok := s.byID[id]; ok {
		return t, nil
	}
	return nil, errors.New("not found")
}

func strPtr(s string) *string { return &s }

func newSupervisorMailFixture(lead *user.User, others ...*user.User) (*NotificationService, *recordingSender, *healthcheck.HealthCheckSession) {
	users := map[string]*user.User{lead.ID: lead}
	for _, u := range others {
		users[u.ID] = u
	}
	sender := &recordingSender{}
	svc := NewNotificationService(sender,
		stubTeams{byID: map[string]*team.Team{"t1": {ID: "t1", Name: "Kabini"}}},
		stubUsers{byID: users}, nil)
	session := &healthcheck.HealthCheckSession{
		ID: "s1", TeamID: "t1", UserID: lead.ID,
		AssessmentPeriod: "2026 - 1st Half", SurveyType: healthcheck.SurveyTypePostWorkshop,
	}
	return svc, sender, session
}

func TestSendPostWorkshopCompletedToSupervisor_EmailsWhoeverTheLeadReportsTo(t *testing.T) {
	t.Setenv("APP_BASE_URL", "")
	lead := &user.User{ID: "lead", Name: "Lee Lead", Email: "lee@x.com", ReportsTo: strPtr("mgr")}
	mgr := &user.User{ID: "mgr", Name: "Mia Manager", Email: "mia@x.com"}
	svc, sender, session := newSupervisorMailFixture(lead, mgr)

	svc.SendPostWorkshopCompletedToSupervisor(context.Background(), session)

	if len(sender.sent) != 1 {
		t.Fatalf("sent %d emails, want 1", len(sender.sent))
	}
	m := sender.sent[0]
	if m.to != "mia@x.com" {
		t.Errorf("sent to %q, want the manager's address", m.to)
	}
	if m.subject != "Teams360 — Post-Workshop Survey Completed (Kabini)" {
		t.Errorf("subject = %q", m.subject)
	}
	for _, want := range []string{"Hi Mia Manager,", "pod - <strong>Kabini</strong>", "Lee Lead", "https://teams360.int.ccs.guidewire.net/login"} {
		if !strings.Contains(m.body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestSendPostWorkshopCompletedToSupervisor_SkipsWhenThereIsNoOneToTell(t *testing.T) {
	cases := map[string]struct {
		lead   *user.User
		others []*user.User
	}{
		"lead reports to nobody": {lead: &user.User{ID: "lead", Name: "Lee"}},
		"reports to themselves":  {lead: &user.User{ID: "lead", Name: "Lee", ReportsTo: strPtr("lead")}},
		"supervisor has no email": {
			lead:   &user.User{ID: "lead", Name: "Lee", ReportsTo: strPtr("mgr")},
			others: []*user.User{{ID: "mgr", Name: "Mia"}},
		},
		"supervisor record missing": {lead: &user.User{ID: "lead", Name: "Lee", ReportsTo: strPtr("ghost")}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, sender, session := newSupervisorMailFixture(tc.lead, tc.others...)
			svc.SendPostWorkshopCompletedToSupervisor(context.Background(), session)
			if len(sender.sent) != 0 {
				t.Fatalf("sent %d emails, want none", len(sender.sent))
			}
		})
	}
}

func TestSendPostWorkshopCompletedToSupervisor_NoSenderConfigured(t *testing.T) {
	svc := NewNotificationService(nil, nil, nil, nil)
	// Must return without touching the nil repositories.
	svc.SendPostWorkshopCompletedToSupervisor(context.Background(), &healthcheck.HealthCheckSession{})
}

func TestSendPostWorkshopCompletedToSupervisor_SendFailureIsNotFatal(t *testing.T) {
	lead := &user.User{ID: "lead", Name: "Lee", ReportsTo: strPtr("mgr")}
	mgr := &user.User{ID: "mgr", Name: "Mia", Email: "mia@x.com"}
	svc, sender, session := newSupervisorMailFixture(lead, mgr)
	sender.err = errors.New("smtp down")

	svc.SendPostWorkshopCompletedToSupervisor(context.Background(), session) // must not panic
	if len(sender.sent) != 1 {
		t.Fatalf("expected one send attempt, got %d", len(sender.sent))
	}
}
